module github.com/Ahsan-Sarbaz/opengl/benchmarks

go 1.27.0

require (
	github.com/Ahsan-Sarbaz/opengl v0.0.0
	github.com/ebitengine/purego v0.11.3
	github.com/go-gl/gl v0.0.0-20260331235117-4566fea9a276
)

require sarbaz.dev/ccall v0.1.0 // indirect

replace github.com/Ahsan-Sarbaz/opengl => ../

replace sarbaz.dev/ccall => ../../ccall
