package ts

import "testing"

func parseHaskell(t *testing.T, src string) Node {
	t.Helper()
	tree, err := Parse(Haskell, []byte(src))
	if err != nil {
		t.Fatalf("Parse(Haskell): %v", err)
	}
	return tree.Root()
}

// hasError reports whether n or a node under it is an error or missing node.
func hasError(n Node) bool {
	if n.IsError() {
		return true
	}
	for _, c := range n.NamedChildren() {
		if hasError(c) {
			return true
		}
	}
	return false
}

// child returns n's first named child of type typ.
func child(t *testing.T, n Node, typ string) Node {
	t.Helper()
	for _, c := range n.NamedChildren() {
		if c.Type() == typ {
			return c
		}
	}
	t.Fatalf("%s has no %s child", n.Type(), typ)
	return Node{}
}

func types(ns []Node) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = n.Type()
	}
	return out
}

func TestParseHaskellModule(t *testing.T) {
	src := "module M (f) where\n\nf :: Int -> Int\nf x = x\n"
	root := parseHaskell(t, src)
	if root.Type() != "haskell" || hasError(root) {
		t.Fatalf("root = %q, error = %v", root.Type(), hasError(root))
	}
	header := child(t, root, "header")
	mod := child(t, header, "module")
	if got := mod.Content([]byte(src)); got != "M" {
		t.Fatalf("module = %q, want M", got)
	}
	// StartByte/EndByte slice the same text Content returns.
	if got := src[mod.StartByte():mod.EndByte()]; got != "M" {
		t.Fatalf("src[StartByte:EndByte] = %q, want M", got)
	}
	if mod.EndCol() != 9 {
		t.Fatalf("EndCol = %d, want 9", mod.EndCol())
	}
	decls := child(t, root, "declarations")
	got := types(decls.NamedChildren())
	if len(got) != 2 || got[0] != "signature" || got[1] != "function" {
		t.Fatalf("declarations = %v, want [signature function]", got)
	}
}

func TestNamedChildrenWithFields(t *testing.T) {
	src := "module M where\nf x = x\n"
	fn := child(t, child(t, parseHaskell(t, src), "declarations"), "function")
	nodes, fields := fn.NamedChildrenWithFields()
	if len(nodes) != len(fields) {
		t.Fatalf("%d nodes, %d fields", len(nodes), len(fields))
	}
	want := types(fn.NamedChildren())
	if got := types(nodes); len(got) != len(want) {
		t.Fatalf("nodes = %v, want %v", got, want)
	}
	for i, n := range nodes {
		if n.Type() != want[i] {
			t.Fatalf("nodes = %v, want %v", types(nodes), want)
		}
		if f, ok := fn.ChildByFieldName(fields[i]); fields[i] != "" && (!ok || f.StartByte() != n.StartByte()) {
			t.Fatalf("field %q of child %d is not ChildByFieldName's", fields[i], i)
		}
	}
	name, _ := fn.ChildByFieldName("name")
	if fields[0] != "name" || name.Content([]byte(src)) != "f" {
		t.Fatalf("first field = %q (%q), want name (f)", fields[0], name.Content([]byte(src)))
	}
	var null Node
	if n, f := null.NamedChildrenWithFields(); n != nil || f != nil {
		t.Fatalf("null node: %v %v", n, f)
	}
}

func TestIsError(t *testing.T) {
	if hasError(parseHaskell(t, "module M where\nf x = x\n")) {
		t.Fatal("valid module has an error node")
	}
	if !hasError(parseHaskell(t, "module M where\nf x = = (\n")) {
		t.Fatal("invalid module has no error node")
	}
	var null Node
	if null.IsError() || null.StartByte() != 0 || null.EndByte() != 0 || null.EndCol() != 0 {
		t.Fatal("null node accessors are not zero")
	}
}

// The three shapes upstream v0.56.0 misparses (provenance.md, Haskell grammar).
func TestHaskellFixedInFork(t *testing.T) {
	t.Run("context after class and declarations", func(t *testing.T) {
		src := "class C a where\n  m :: a\ndata D = D\ntype T = Int\n" +
			"class Eq a => K a where\n  k :: a -> Bool\nf = 1\n"
		root := parseHaskell(t, src)
		if hasError(root) {
			t.Fatal("error node")
		}
		got := types(child(t, root, "declarations").NamedChildren())
		want := []string{"class", "data_type", "type_synomym", "class", "bind"}
		if len(got) != len(want) {
			t.Fatalf("declarations = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("declarations = %v, want %v", got, want)
			}
		}
	})
	t.Run("qualified record pattern in cons pattern", func(t *testing.T) {
		src := "module M where\nf cs = case cs of\n  (P.C{ P.n = n }:_) -> Just n\n"
		root := parseHaskell(t, src)
		if hasError(root) {
			t.Fatal("error node")
		}
		if got := child(t, child(t, root, "header"), "module").Content([]byte(src)); got != "M" {
			t.Fatalf("module = %q, want M", got)
		}
		if decls := child(t, root, "declarations"); decls.StartLine() != 2 {
			t.Fatalf("declarations start on line %d, want 2", decls.StartLine())
		}
	})
	t.Run("typed-pattern parameter", func(t *testing.T) {
		src := "module M where\nf (x :: T) = x\n"
		root := parseHaskell(t, src)
		if hasError(root) {
			t.Fatal("error node")
		}
		fn := child(t, child(t, root, "declarations"), "function")
		if name, ok := fn.ChildByFieldName("name"); !ok || name.Content([]byte(src)) != "f" {
			t.Fatal("function f not found")
		}
	})
}
