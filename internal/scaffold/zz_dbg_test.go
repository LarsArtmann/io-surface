package scaffold

import (
	"fmt"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"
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
