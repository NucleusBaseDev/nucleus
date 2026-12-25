package licences

import (
	"embed"
	"path"
)

// Go's own licence and patent grant, for the standard library and runtime.
// They are copies because some installations of Go leave the files out; a test
// compares them with the installed ones.
//
//go:embed golang
var golangFiles embed.FS

// goItself is the standard library and runtime. The version isn't in the
// file: the binary holds it (go version -m).
func goItself() pkg {
	p := pkg{Source: golang, Name: "std (the Go standard library and runtime, https://go.dev)"}
	for _, name := range []string{"LICENSE", "PATENTS"} {
		raw, err := golangFiles.ReadFile(path.Join("golang", name))
		if err != nil {
			panic(err) // embedded
		}
		p.Files = append(p.Files, file{Name: name, Text: clean(raw)})
	}
	return p
}
