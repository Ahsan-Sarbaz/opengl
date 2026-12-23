package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// param is one resolved argument.
type param struct {
	Name string
	Type string
}

// fn is a command resolved to Go types.
type fn struct {
	CName   string // glDrawArrays
	GoName  string // DrawArrays
	VarName string // pDrawArrays
	Params  []param
	Ret     string
	Origin  string // GL 1.1, or the extension that introduced it
	// CoreVersion is the version that introduced this command, or 0 when it
	// arrived only through an extension, and Exts every extension providing
	// it. What Init and MissingBelow decide with.
	CoreVersion float64
	Exts        []string
	// Gap is the versions the core profile left the command out, if it did.
	Gap [2]float64
	// Doc replaces the generated doc comment, for the WithOffset forms.
	Doc string
}

func resolveFn(c command, fs *featureSet) (fn, error) {
	f := fn{
		CName:       c.Proto.name,
		GoName:      exportName(c.Proto.name),
		Origin:      fs.origin[c.Proto.name],
		CoreVersion: fs.coreVersion[c.Proto.name],
		Exts:        fs.providers[c.Proto.name],
		Gap:         fs.gap[c.Proto.name],
	}
	f.VarName = "p" + f.GoName
	ret, err := goType(c.Proto.ctype)
	if err != nil {
		return f, fmt.Errorf("%s: return: %w", f.CName, err)
	}
	if isCallback(ret) {
		return f, fmt.Errorf("%s: returns a callback", f.CName)
	}
	f.Ret = ret
	for _, p := range c.Param {
		t, err := goType(p.ctype)
		if err != nil {
			return f, fmt.Errorf("%s: param %s: %w", f.CName, p.name, err)
		}
		if t == "" {
			return f, fmt.Errorf("%s: param %s: void", f.CName, p.name)
		}
		f.Params = append(f.Params, param{Name: paramName(p.name), Type: t})
	}
	for i, p := range f.Params {
		for _, q := range f.Params[:i] {
			if p.Name == q.Name {
				return f, fmt.Errorf("%s: two parameters named %s", f.CName, p.Name)
			}
		}
	}
	return f, nil
}

// fits says why ccall cannot make this call, if it cannot.
func (f fn) fits() error {
	if len(f.Params) > 15 {
		return fmt.Errorf("%d parameters, past ccall's 15", len(f.Params))
	}
	return nil
}

// withOffset is go-gl's form of each command that takes a buffer offset where
// C has a pointer: the parameter becomes a uintptr, so a caller passes a number
// and vet has no conversion to object to.
var withOffset = []struct {
	cmd, name, param, typ string
}{
	{"glDrawElements", "DrawElementsWithOffset", "indices", "uintptr"},
	{"glDrawElementsBaseVertex", "DrawElementsBaseVertexWithOffset", "indices", "uintptr"},
	{"glGetVertexAttribPointerv", "GetVertexAttribPointerWithOffsetv", "pointer", "**uintptr"},
	{"glVertexAttribIPointer", "VertexAttribIPointerWithOffset", "pointer", "uintptr"},
	{"glVertexAttribLPointer", "VertexAttribLPointerWithOffset", "pointer", "uintptr"},
	{"glVertexAttribPointer", "VertexAttribPointerWithOffset", "pointer", "uintptr"},
}

// offsetForms returns the withOffset forms of whichever of fns this API has.
func offsetForms(fns []fn) ([]fn, error) {
	var out []fn
	for _, w := range withOffset {
		i := slices.IndexFunc(fns, func(f fn) bool { return f.CName == w.cmd })
		if i < 0 {
			continue
		}
		f := fns[i]
		f.Params = slices.Clone(f.Params)
		j := slices.IndexFunc(f.Params, func(p param) bool { return p.Name == w.param })
		if j < 0 {
			return nil, fmt.Errorf("%s has no parameter %s", w.cmd, w.param)
		}
		f.Params[j] = param{Name: "offset", Type: w.typ}
		if w.param == "indices" {
			f.Params[j].Name = "indices"
		}
		f.GoName = w.name
		f.Doc = fmt.Sprintf("// %s is %s with %s given as an offset into the bound buffer.\n", w.name, w.cmd, w.param)
		out = append(out, f)
	}
	return out, nil
}

func (f fn) signature() string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(", f.GoName)
	for i, p := range f.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %s", p.Name, p.Type)
	}
	b.WriteByte(')')
	if f.Ret != "" {
		b.WriteByte(' ')
		b.WriteString(f.Ret)
	}
	return b.String()
}

// kinds is the ccall.Frame Kinds expression for f, or "" when every argument
// is one an ABI places as an 8-byte integer. Only floats, and integers past
// the eighth, which may go on a packed stack, need marking.
func (f fn) kinds() string {
	var terms []string
	ints := 0
	for i, p := range f.Params {
		k := kind(p.Type)
		mark := isFloat(p.Type)
		if !mark {
			mark = ints >= 8 && k != "Int"
			ints++
		}
		if !mark {
			continue
		}
		if i == 0 {
			terms = append(terms, "ccall."+k)
		} else {
			terms = append(terms, fmt.Sprintf("ccall.%s<<%d", k, 4*i))
		}
	}
	return strings.Join(terms, " | ")
}

// argExpr is how p reaches CallN. A conversion that is a function call is made
// into a local first, by prelude: a call can grow the stack, and nothing may
// run between converting a Go address to a uintptr and the call itself.
func argExpr(i int, p param) (prelude, arg string) {
	switch {
	case p.Type == "float32":
		return fmt.Sprintf("%s := ccall.F32(%s)", local(i), p.Name), local(i)
	case p.Type == "float64":
		return fmt.Sprintf("%s := ccall.F64(%s)", local(i), p.Name), local(i)
	case p.Type == "bool":
		return fmt.Sprintf("%s := binding.Bool(%s)", local(i), p.Name), local(i)
	case p.Type == "unsafe.Pointer":
		return "", "uintptr(" + p.Name + ")"
	case strings.HasPrefix(p.Type, "*"):
		return "", "uintptr(unsafe.Pointer(" + p.Name + "))"
	case p.Type == "uintptr":
		return "", p.Name
	default:
		return "", "uintptr(" + p.Name + ")"
	}
}

// retExpr converts the call's raw result back to the declared return type. A C
// return narrower than a register leaves the rest of it undefined, which each
// conversion but uintptr's discards.
func retExpr(t string) string {
	switch {
	case t == "bool":
		return "r1&0xff != 0"
	case t == "float32":
		return "fr.Float32Result()"
	case t == "float64":
		return "fr.Float64Result()"
	case t == "unsafe.Pointer":
		return "binding.Addr(r1)"
	case strings.HasPrefix(t, "*"):
		return "(" + t + ")(binding.Addr(r1))"
	case t == "uintptr":
		return "r1"
	default:
		return t + "(r1)"
	}
}

func emitCommands(pkg string, fns []fn) []byte {
	var b bytes.Buffer
	header(&b, pkg)
	b.WriteString("import (\n\t\"runtime\"\n\t\"unsafe\"\n\n\t\"github.com/oozl-ui/ccall\"\n\t\"github.com/oozl-ui/opengl/internal/binding\"\n)\n\n")
	b.WriteString("var (\n\t_ unsafe.Pointer\n\t_ = runtime.KeepAlive\n\t_ = binding.Addr\n)\n\n")
	for _, f := range fns {
		if f.Doc != "" {
			b.WriteString(f.Doc)
		} else {
			fmt.Fprintf(&b, "// %s is %s, from %s.\n", f.GoName, f.CName, f.Origin)
		}
		// Not inlined: each inlined copy would add its own ccall.Frame to the caller.
		b.WriteString("//\n//go:noinline\n")
		b.WriteString(f.signature())
		fmt.Fprintf(&b, " {\n\tif %s == 0 {\n\t\tunresolved(%q)\n\t}\n", f.VarName, f.CName)
		emitCall(&b, f)
		b.WriteString("}\n\n")
	}
	return b.Bytes()
}

func emitCall(b *bytes.Buffer, f fn) {
	for _, p := range f.Params {
		if isCallback(p.Type) {
			emitDebugSet(b, f)
			return
		}
	}
	var args []string
	for i, p := range f.Params {
		pre, arg := argExpr(i, p)
		if pre != "" {
			fmt.Fprintf(b, "\t%s\n", pre)
		}
		args = append(args, arg)
	}
	// Result32 where the result has at most 32 bits: then nothing is written to
	// the Frame, which a window procedure in Go, run in the middle of the call
	// on Windows, may have moved with the stack.
	kinds := f.kinds()
	switch f.Ret {
	case "", "bool", "int32", "uint32":
		if kinds != "" {
			kinds += " | "
		}
		kinds += "ccall.Result32"
	}
	if kinds != "" {
		fmt.Fprintf(b, "\tfr := &ccall.Frame{Kinds: %s}\n", kinds)
	} else {
		b.WriteString("\tfr := new(ccall.Frame)\n")
	}
	call := fmt.Sprintf("fr.Call%d(%s", len(args), f.VarName)
	if len(args) > 0 {
		call += ", " + strings.Join(args, ", ")
	}
	call += ")"
	// A pointer converted to uintptr is a number to the garbage collector, and
	// CallN is not one of the functions the compiler keeps such an argument
	// alive across. Without this the data, and everything it points to, could
	// be collected while C still reads it. Then the debug log, which is how a
	// message reaches Go without GL calling it; see internal/binding.
	var after strings.Builder
	for _, p := range f.Params {
		if isPointer(p.Type) {
			fmt.Fprintf(&after, "\truntime.KeepAlive(%s)\n", p.Name)
		}
	}
	after.WriteString("\tdebugLog.Drain()\n")
	switch {
	case f.Ret == "":
		fmt.Fprintf(b, "\t%s\n%s", call, after.String())
	case isFloat(f.Ret):
		fmt.Fprintf(b, "\t%s\n%s\treturn %s\n", call, after.String(), retExpr(f.Ret))
	default:
		fmt.Fprintf(b, "\tr1 := %s\n%s\treturn %s\n", call, after.String(), retExpr(f.Ret))
	}
}

// emitDebugSet writes a callback setter, which never hands GL a Go function:
// it records it, and the matching log getter delivers to it.
func emitDebugSet(b *bytes.Buffer, f fn) {
	if len(f.Params) != 2 || !isCallback(f.Params[0].Type) || f.Params[1].Type != "unsafe.Pointer" {
		panic(f.CName + ": a callback setter of an unexpected shape")
	}
	getLog := "p" + strings.Replace(f.GoName, "DebugMessageCallback", "GetDebugMessageLog", 1)
	set := "Set"
	if f.Params[0].Type == "DebugProcAMD" {
		set = "SetAMD"
	}
	fmt.Fprintf(b, "\tif %s == 0 {\n\t\tunresolved(%q)\n\t}\n", getLog, "gl"+strings.TrimPrefix(getLog, "p"))
	fmt.Fprintf(b, "\tdebugLog.%s(%s, %s, %s, &%s, pGetIntegerv)\n", set, f.Params[0].Name, f.Params[1].Name, f.VarName, getLog)
}

// emitProcs writes the entry points and the table Init walks. A table rather
// than one statement per command: at a thousand commands the straight-line
// version is a function no compiler enjoys.
func emitProcs(pkg string, fns []fn) []byte {
	var b bytes.Buffer
	header(&b, pkg)
	b.WriteString("import \"github.com/oozl-ui/opengl/internal/binding\"\n\nvar (\n")
	for _, f := range fns {
		fmt.Fprintf(&b, "\t%s uintptr\n", f.VarName)
	}
	b.WriteString(")\n\n")
	b.WriteString(`// procs is every entry point, sorted by name, with the version that introduced
// it, or 0 if only extensions provide it, the versions whose core profile left
// it out, and the extensions that provide it. Init keeps an entry point only if
// the context has one of those.
var procs = [...]binding.Proc{
`)
	for _, f := range fns {
		fmt.Fprintf(&b, "\t{Name: %q, P: &%s", f.CName, f.VarName)
		if f.CoreVersion > 0 {
			fmt.Fprintf(&b, ", Ver: %g", f.CoreVersion)
		}
		if f.Gap[1] > 0 {
			fmt.Fprintf(&b, ", Gap: [2]float64{%g, %g}", f.Gap[0], f.Gap[1])
		}
		if len(f.Exts) > 0 {
			q := make([]string, len(f.Exts))
			for i, x := range f.Exts {
				q[i] = fmt.Sprintf("%q", x)
			}
			fmt.Fprintf(&b, ", Exts: []string{%s}", strings.Join(q, ", "))
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n")
	return b.Bytes()
}

func emitEnums(pkg string, enums []enumDef) []byte {
	var b bytes.Buffer
	header(&b, pkg)
	b.WriteString("const (\n")
	for _, e := range enums {
		fmt.Fprintf(&b, "\t// %s, from %s.\n\t%s = %s\n", e.Name, e.Origin, exportName(e.Name), e.Value)
	}
	b.WriteString(")\n")
	return b.Bytes()
}

// emitHandle writes HandleARB for one side of the Apple split.
func emitHandle(pkg string, apple bool) []byte {
	var b bytes.Buffer
	tag, typ, what := "!darwin && !ios", "uint32", "unsigned int everywhere but Apple's platforms"
	if apple {
		tag, typ, what = "darwin || ios", "uintptr", "void * on Apple's platforms"
	}
	fmt.Fprintf(&b, "//go:build %s\n\n", tag)
	header(&b, pkg)
	fmt.Fprintf(&b, "// HandleARB is GLhandleARB, which is %s.\ntype HandleARB = %s\n", what, typ)
	return b.Bytes()
}

func header(b *bytes.Buffer, pkg string) {
	fmt.Fprintf(b, "// Code generated by internal/cmd/glgen. DO NOT EDIT.\n\npackage %s\n\n", pkg)
}
