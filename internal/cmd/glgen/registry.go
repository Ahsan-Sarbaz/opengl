package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The subset of gl.xml this generator reads. The registry carries far more --
// GLX and WGL namespaces, groups, aliases, doc comments -- and none of it
// affects what a Go binding needs.
type registry struct {
	Enums      []enumBlock `xml:"enums"`
	Commands   commandList `xml:"commands"`
	Features   []feature   `xml:"feature"`
	Extensions struct {
		Extension []extension `xml:"extension"`
	} `xml:"extensions"`
}

type enumBlock struct {
	Namespace string `xml:"namespace,attr"`
	Enum      []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
		Type  string `xml:"type,attr"`
		API   string `xml:"api,attr"`
	} `xml:"enum"`
}

type commandList struct {
	Command []command `xml:"command"`
}

type command struct {
	Proto sig    `xml:"proto"`
	Param []sig  `xml:"param"`
	Alias string `xml:"alias"`
}

// sig is a <proto> or <param>: mixed content where the C type is split across
// character data and a <ptype> element, with the identifier in <name>. The
// pointer stars live in the character data, so the text has to be kept in order
// rather than collected.
type sig struct {
	InnerXML string `xml:",innerxml"`

	ctype string // resolved C type, e.g. "const GLchar *"
	name  string // identifier
}

// parse splits the mixed content into a C type and a name.
func (s *sig) parse() error {
	d := xml.NewDecoder(strings.NewReader(s.InnerXML))
	var ctype strings.Builder
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.CharData:
			ctype.WriteString(string(t))
		case xml.StartElement:
			var inner string
			if err := d.DecodeElement(&inner, &t); err != nil {
				return err
			}
			switch t.Name.Local {
			case "name":
				s.name = strings.TrimSpace(inner)
			default: // ptype, and anything else that names a type
				ctype.WriteString(inner)
			}
		}
	}
	s.ctype = strings.Join(strings.Fields(ctype.String()), " ")
	return nil
}

type feature struct {
	API     string   `xml:"api,attr"`
	Name    string   `xml:"name,attr"`
	Number  string   `xml:"number,attr"`
	Require []reqrem `xml:"require"`
	Remove  []reqrem `xml:"remove"`
}

type extension struct {
	Name      string   `xml:"name,attr"`
	Supported string   `xml:"supported,attr"`
	Require   []reqrem `xml:"require"`
	Remove    []reqrem `xml:"remove"`
}

type reqrem struct {
	Profile string `xml:"profile,attr"`
	API     string `xml:"api,attr"`
	Enum    []struct {
		Name string `xml:"name,attr"`
	} `xml:"enum"`
	Command []struct {
		Name string `xml:"name,attr"`
	} `xml:"command"`
}

func loadRegistry(path string) (*registry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r registry
	if err := xml.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	for i := range r.Commands.Command {
		c := &r.Commands.Command[i]
		if err := c.Proto.parse(); err != nil {
			return nil, fmt.Errorf("command %d proto: %w", i, err)
		}
		for j := range c.Param {
			if err := c.Param[j].parse(); err != nil {
				return nil, fmt.Errorf("command %s param %d: %w", c.Proto.name, j, err)
			}
		}
	}
	return &r, nil
}

// featureSet is the resolved API surface: which commands and enums a given
// api, version and profile actually has.
type featureSet struct {
	commands []command
	enums    []enumDef
	// origin names where a command first appeared, for the doc comment: "GL
	// 4.3", or an extension's name.
	origin map[string]string
	// coreVersion is the version that introduced a command, 0 if only
	// extensions provide it.
	coreVersion map[string]float64
	// providers is every extension that provides a command, sorted.
	providers map[string][]string
	// gap is the versions a command was out of the core profile, from the one
	// that removed it to the one that required it again.
	gap map[string][2]float64
	// extensions is every extension the api and profile support, sorted.
	extensions []string
}

type enumDef struct {
	Name   string
	Value  string
	Origin string
}

// featureLabel is how a doc comment names a version: "GL 4.6", "GL ES 3.2".
func featureLabel(api, number string) string {
	if api == "gl" {
		return "GL " + number
	}
	return "GL ES " + number
}

// resolve walks the registry the way Khronos's own generator does: features in
// ascending version order, each applying its requires and then its removes, so
// a symbol the core profile dropped is gone even though an earlier version
// required it. Extensions are applied last and never remove anything.
//
// A require or remove names the api and profile it applies to, if any, and an
// extension the apis it supports: GL_EXT_separate_shader_objects is supported
// by both, but half of its commands are required for gles2 alone, which is how
// a binding generated without the attribute ends up with GLES entry points that
// no desktop driver has.
func (r *registry) resolve(api string, maxVersion float64, profile string, wantExt bool) (*featureSet, error) {
	byName := map[string]command{}
	for _, c := range r.Commands.Command {
		byName[c.Proto.name] = c
	}
	// An enum may be defined twice, once for each api with a different value:
	// GL_ACTIVE_PROGRAM_EXT is 0x8B8D for gl and 0x8259 for gles2. The one for
	// this api wins over an unqualified one wherever it appears.
	enumValue := map[string]string{}
	qualified := map[string]bool{}
	for _, blk := range r.Enums {
		if blk.Namespace != "GL" {
			continue
		}
		for _, e := range blk.Enum {
			switch {
			case e.API != "" && e.API != api:
				continue
			case e.API == "" && qualified[e.Name]:
				continue
			}
			if v, ok := enumValue[e.Name]; ok && v != e.Value && e.API == "" {
				return nil, fmt.Errorf("enum %s is defined as both %s and %s", e.Name, v, e.Value)
			}
			enumValue[e.Name] = e.Value
			qualified[e.Name] = qualified[e.Name] || e.API != ""
		}
	}

	// Both are maps and not slices for the same reason: an enum required by GL
	// 1.0, removed by the core profile, and required again by 4.3 -- the debug
	// enums do exactly this -- would otherwise be emitted twice.
	cmds := map[string]string{}
	enums := map[string]string{}
	fs := &featureSet{origin: map[string]string{}, coreVersion: map[string]float64{}, providers: map[string][]string{}, gap: map[string][2]float64{}}

	feats := make([]feature, 0, len(r.Features))
	for _, f := range r.Features {
		if f.API != api {
			continue
		}
		n, err := strconv.ParseFloat(f.Number, 64)
		if err != nil {
			return nil, fmt.Errorf("feature %s: version %q: %w", f.Name, f.Number, err)
		}
		if n <= maxVersion {
			feats = append(feats, f)
		}
	}
	sort.SliceStable(feats, func(i, j int) bool {
		a, _ := strconv.ParseFloat(feats[i].Number, 64)
		b, _ := strconv.ParseFloat(feats[j].Number, 64)
		return a < b
	})
	if len(feats) == 0 {
		return nil, fmt.Errorf("the registry has no %s features up to %g", api, maxVersion)
	}

	applies := func(rr reqrem) bool {
		return (rr.Profile == "" || rr.Profile == profile) && (rr.API == "" || rr.API == api)
	}
	// A command the core profile removed and a later version required again --
	// glGetPointerv, removed by 3.2 and core again from 4.3 -- keeps the version
	// that introduced it, and the versions that left it out are its gap.
	cmdVersion, removedAt := map[string]float64{}, map[string]float64{}
	for _, f := range feats {
		label := featureLabel(api, f.Number)
		number, _ := strconv.ParseFloat(f.Number, 64)
		for _, rr := range f.Require {
			if !applies(rr) {
				continue
			}
			for _, c := range rr.Command {
				if _, ok := cmds[c.Name]; ok {
					continue
				}
				if r, ok := removedAt[c.Name]; ok {
					fs.gap[c.Name] = [2]float64{r, number}
					cmds[c.Name] = fmt.Sprintf("%s; the core profile left it out from %g until %s", featureLabel(api, strconv.FormatFloat(cmdVersion[c.Name], 'g', -1, 64)), r, f.Number)
					continue
				}
				cmds[c.Name], cmdVersion[c.Name] = label, number
			}
			for _, e := range rr.Enum {
				if _, ok := enums[e.Name]; !ok {
					enums[e.Name] = label
				}
			}
		}
		for _, rr := range f.Remove {
			if !applies(rr) {
				continue
			}
			for _, c := range rr.Command {
				if _, ok := cmds[c.Name]; ok {
					removedAt[c.Name] = number
				}
				delete(cmds, c.Name)
			}
			for _, e := range rr.Enum {
				delete(enums, e.Name)
			}
		}
	}
	for n := range cmds {
		fs.coreVersion[n] = cmdVersion[n]
	}

	if wantExt {
		exts := append([]extension(nil), r.Extensions.Extension...)
		sort.Slice(exts, func(i, j int) bool { return exts[i].Name < exts[j].Name })
		for _, ex := range exts {
			if !supports(ex.Supported, api, profile) {
				continue
			}
			fs.extensions = append(fs.extensions, ex.Name)
			for _, rr := range ex.Require {
				if !applies(rr) {
					continue
				}
				for _, c := range rr.Command {
					if _, ok := cmds[c.Name]; !ok {
						cmds[c.Name] = ex.Name
					}
				}
				for _, e := range rr.Enum {
					if _, ok := enums[e.Name]; !ok {
						enums[e.Name] = ex.Name
					}
				}
			}
		}
	}

	// Who provides a command is a wider question than what is generated. An
	// extension the registry marks for the compatibility profile alone may still
	// be listed by a core context, Mesa's GL_AMD_gpu_shader_int64 for one, and
	// provide a command this binding has through another extension. Init asks
	// the context's own list, so every extension of the api counts here.
	if wantExt {
		for _, ex := range r.Extensions.Extension {
			if !supportsAPI(ex.Supported, api) {
				continue
			}
			for _, rr := range ex.Require {
				if !applies(rr) {
					continue
				}
				for _, c := range rr.Command {
					if _, ok := cmds[c.Name]; ok && !slices.Contains(fs.providers[c.Name], ex.Name) {
						fs.providers[c.Name] = append(fs.providers[c.Name], ex.Name)
					}
				}
			}
		}
		for _, p := range fs.providers {
			slices.Sort(p)
		}
	}

	// Materialize both from the maps, so what survived every remove is what is
	// emitted. An enum the registry never gave a value is an error: a require
	// naming one is a registry this generator has not seen the like of.
	for name, origin := range enums {
		v, ok := enumValue[name]
		if !ok {
			return nil, fmt.Errorf("%s requires enum %s, which has no value for %s", origin, name, api)
		}
		fs.enums = append(fs.enums, enumDef{Name: name, Value: v, Origin: origin})
	}
	sort.Slice(fs.enums, func(i, j int) bool { return fs.enums[i].Name < fs.enums[j].Name })

	for _, n := range slices.Sorted(maps.Keys(cmds)) {
		c, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("%s requires %s, which the registry does not define", cmds[n], n)
		}
		fs.origin[n] = cmds[n]
		fs.commands = append(fs.commands, c)
	}
	return fs, nil
}

// supportsAPI reports whether an extension's supported attribute names the api
// in any profile.
func supportsAPI(attr, api string) bool {
	for _, a := range strings.Split(attr, "|") {
		if a == api || api == "gl" && a == "glcore" {
			return true
		}
	}
	return false
}

// supports reads an extension's supported="gl|glcore|gles2" attribute. The core
// profile is "glcore"; the compatibility profile is "gl".
func supports(attr, api, profile string) bool {
	want := api
	if api == "gl" && profile == "core" {
		want = "glcore"
	}
	return slices.Contains(strings.Split(attr, "|"), want)
}
