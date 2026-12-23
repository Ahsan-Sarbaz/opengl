// Command glgen generates this module's OpenGL and OpenGL ES bindings from the
// Khronos registry.
//
// The registry (gl.xml, vendored beside this file) is the authority on what the
// API is: every command, every enum, which version or extension introduced it,
// and which of them the core profile removed. Generating from it is what makes
// the binding complete rather than whatever a hand-written one happened to need,
// and what makes a future GL version a re-run rather than an edit.
//
// It generates every extension the API and profile support, because what a
// consumer may want to call is not the generator's business. What a program
// requires is a separate question, and it asks MissingBelow.
//
//	go run ./internal/cmd/glgen                                   # GL 4.6 core, into the module root
//	go run ./internal/cmd/glgen -api gles2 -version 3.2 -pkg gles -out gles
//	go run ./internal/cmd/glgen -fetch                            # refresh gl.xml first
package main

import (
	"flag"
	"fmt"
	"go/format"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const registryURL = "https://raw.githubusercontent.com/KhronosGroup/OpenGL-Registry/main/xml/gl.xml"

func main() {
	log.SetFlags(0)
	log.SetPrefix("glgen: ")

	var (
		xmlPath = flag.String("xml", "", "registry to read (default: gl.xml beside this command)")
		out     = flag.String("out", "", "package directory to write (default: the module root)")
		pkg     = flag.String("pkg", "opengl", "package name")
		api     = flag.String("api", "gl", "registry api: gl or gles2")
		version = flag.String("version", "4.6", "highest API version to include")
		profile = flag.String("profile", "core", "core or compatibility; gl only")
		exts    = flag.Bool("extensions", true, "include every extension the api and profile support")
		fetch   = flag.Bool("fetch", false, "download a fresh gl.xml before generating")
	)
	flag.Parse()

	root, err := moduleRoot()
	if err != nil {
		log.Fatal(err)
	}
	if *xmlPath == "" {
		*xmlPath = filepath.Join(root, "internal", "cmd", "glgen", "gl.xml")
	}
	if *out == "" {
		*out = root
	}
	if *api != "gl" {
		*profile = ""
	}
	if *fetch {
		if err := download(registryURL, *xmlPath); err != nil {
			log.Fatalf("fetch registry: %v", err)
		}
		log.Printf("fetched %s", *xmlPath)
	}

	maxVer, err := strconv.ParseFloat(*version, 64)
	if err != nil {
		log.Fatalf("bad -version %q: %v", *version, err)
	}
	reg, err := loadRegistry(*xmlPath)
	if err != nil {
		log.Fatalf("read registry: %v", err)
	}
	g, err := generate(reg, *pkg, *api, *version, maxVer, *profile, *exts)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(g.files)) {
		path := filepath.Join(*out, name)
		if g.files[name] != nil {
			if err := os.WriteFile(path, g.files[name], 0o644); err != nil {
				log.Fatal(err)
			}
		} else if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			log.Fatal(err)
		}
	}
	for _, s := range g.skipped {
		log.Printf("left out %s", s)
	}
	log.Printf("%s: %d commands, %d enums, %d extensions -> %s",
		strings.TrimSpace(*api+" "+*version+" "+*profile), g.commands, g.enums, g.extensions, *out)
}

// generated is one package's files, formatted, by name. A nil file is one this
// configuration does not have, which a previous one may have written.
type generated struct {
	files                       map[string][]byte
	skipped                     []string
	commands, enums, extensions int
}

func generate(reg *registry, pkg, api, version string, maxVer float64, profile string, exts bool) (*generated, error) {
	fs, err := reg.resolve(api, maxVer, profile, exts)
	if err != nil {
		return nil, fmt.Errorf("resolve %s %s %s: %w", api, version, profile, err)
	}
	g := &generated{files: map[string][]byte{}, enums: len(fs.enums), extensions: len(fs.extensions)}
	var fns []fn
	handle := false
	for _, c := range fs.commands {
		f, err := resolveFn(c, fs)
		if err != nil {
			return nil, err
		}
		// The call path's limit, checked here rather than found at the first
		// call. Nothing in GL 4.6 core or GLES 3.2 reaches it; only the
		// compatibility profile's multicast copies do.
		if err := f.fits(); err != nil {
			g.skipped = append(g.skipped, fmt.Sprintf("%s (%v)", f.CName, err))
			continue
		}
		for _, p := range append(f.Params, param{Type: f.Ret}) {
			handle = handle || strings.TrimLeft(p.Type, "*") == "HandleARB"
		}
		fns = append(fns, f)
	}
	g.commands = len(fns)
	forms, err := offsetForms(fns)
	if err != nil {
		return nil, err
	}
	src := map[string][]byte{
		"commands.go":      emitCommands(pkg, sortedByGoName(append(fns, forms...))),
		"procs.go":         emitProcs(pkg, fns),
		"enums.go":         emitEnums(pkg, fs.enums),
		"generated.go":     emitMeta(pkg, api, version, profile, fs.extensions, g.skipped, len(fns), len(fs.enums)),
		"handle_darwin.go": nil,
		"handle_other.go":  nil,
	}
	if handle {
		src["handle_darwin.go"], src["handle_other.go"] = emitHandle(pkg, true), emitHandle(pkg, false)
	}
	for name, b := range src {
		if b == nil {
			g.files[name] = nil
			continue
		}
		formatted, err := format.Source(b)
		if err != nil {
			return nil, fmt.Errorf("format %s: %w", name, err)
		}
		g.files[name] = formatted
	}
	return g, nil
}

func sortedByGoName(fns []fn) []fn {
	return slices.SortedFunc(slices.Values(fns), func(a, b fn) int { return strings.Compare(a.GoName, b.GoName) })
}

// emitMeta records what the package was generated from, so a binary can report
// it and a regeneration with different flags is visible in the diff.
func emitMeta(pkg, api, version, profile string, exts, skipped []string, ncmd, nenum int) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "// Code generated by internal/cmd/glgen. DO NOT EDIT.\n\npackage %s\n\n", pkg)
	b.WriteString("// What this package was generated from. Re-run internal/cmd/glgen to change it.\nconst (\n")
	fmt.Fprintf(&b, "\tAPI     = %q\n\tVersion = %q\n", api, version)
	if profile != "" {
		fmt.Fprintf(&b, "\tProfile = %q\n", profile)
	}
	fmt.Fprintf(&b, "\n\tCommandCount = %d\n\tEnumCount    = %d\n)\n\n", ncmd, nenum)
	if len(skipped) > 0 {
		b.WriteString("// Left out, because github.com/oozl-ui/ccall cannot make the call:\n//\n")
		for _, s := range skipped {
			fmt.Fprintf(&b, "//   - %s\n", s)
		}
		b.WriteString("\n")
	}
	b.WriteString("// Extensions is every extension generated in, beyond the core version above.\n" +
		"// Whether a context has one is a question for HasExtension.\nvar Extensions = []string{\n")
	for _, x := range exts {
		fmt.Fprintf(&b, "\t%q,\n", x)
	}
	b.WriteString("}\n")
	return []byte(b.String())
}

func download(url, path string) error {
	c := &http.Client{Timeout: 2 * time.Minute}
	resp, err := c.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// moduleRoot walks up to the directory holding go.mod, so the command works
// from anywhere in the tree.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod above %s", dir)
		}
		dir = parent
	}
}
