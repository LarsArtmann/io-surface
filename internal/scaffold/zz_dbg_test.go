package scaffold

import (
	"fmt"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

	"github.com/larsartmann/io-surface/internal/extract"
)

func TestZZDbg(t *testing.T) {
	src := []byte("sites: {\n\t\"a\": {\n\t\tfamily: \"x\"\n\t}\n}\n")
	f, _ := parser.ParseFile("f", src)
	st := f.Decls[0].(*ast.Field).Value.(*ast.StructLit)
	for _, e := range st.Elts {
		fmt.Printf("%T %v\n", e, e)
	}
	inner := st.Elts[0].(*ast.Field).Value.(*ast.StructLit)
	for _, e := range inner.Elts {
		fmt.Printf("  %T pos=%d end=%d %q\n", e, e.Pos().Position().Offset, e.End().Position().Offset, string(src[e.Pos().Position().Offset:e.End().Position().Offset]))
	}
}

func TestZZDbg2(t *testing.T) {
	src := []byte("package io_surface\n\nsites: {\n\t\"a.Read\": {\n\t\tfamily: \"file-read\"\n\t}\n}\n")
	r := &refresher{src: src}
	f, _ := parser.ParseFile("f", src)
	r.refreshSites(topStruct(f, "sites"), []*extract.Site{refreshSite("a.Read", "file-read", []string{"a.go:9"}, nil)})
	for _, s := range r.splices {
		fmt.Printf("splice %d:%d %q\n", s.start, s.end, s.text)
	}
	out, err := r.apply()
	fmt.Printf("err=%v\n%s\n", err, out)
}
