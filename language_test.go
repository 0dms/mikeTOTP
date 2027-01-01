package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func useFrench(t *testing.T) {
	language = "fr"
	t.Cleanup(func() { language = "" })
}

func TestChooseLanguage(t *testing.T) {
	for _, c := range []struct {
		preferred string
		want      string
	}{
		{"", ""}, {"fr-CA,en-CA", "fr"}, {"en-CA,fr-CA", ""}, {"es-ES,fr-FR,en", "fr"},
		{"fr_CA.UTF-8", "fr"}, {"fr", "fr"}, {"de", ""}, {"fro", ""},
	} {
		if got := chooseLanguage(strings.Split(c.preferred, ",")); got != c.want {
			t.Errorf("%q: %q, want %q", c.preferred, got, c.want)
		}
	}
}

func TestTranslatedErrors(t *testing.T) {
	inner := errors.New("could not reach GitHub")
	e := userErrorf("could not replace the old version: %w", inner)
	if !errors.Is(e, inner) || e.Error() != "could not replace the old version: could not reach GitHub" || trError(e) != e.Error() {
		t.Fatalf("English: %v, %s", e, trError(e))
	}
	useFrench(t)
	for _, c := range []struct {
		e    error
		want string
	}{
		{e, "impossible de remplacer l’ancienne version : GitHub est inaccessible"},
		{userErrorf("%s is already used by account %s", "F5", "udem"), "F5 est déjà utilisé par le compte udem."},
		{errors.New("not translated: 100%"), "not translated: 100%"},
	} {
		if got := trError(c.e); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// TestFrenchIsComplete compares the translations with the texts in the code of
// every platform.
func TestFrenchIsComplete(t *testing.T) {
	files, e := os.ReadDir(".")
	if e != nil {
		t.Fatal(e)
	}
	texts := map[string]bool{}            // every string in the code
	constants := map[string][]string{}    // by name, as they differ per platform
	needed := map[string]token.Position{} // passed to tr or userErrorf
	type use struct {
		name string
		at   token.Position
	}
	var named []use
	set := token.NewFileSet()
	value := func(x ast.Expr) (string, bool) {
		l, ok := x.(*ast.BasicLit)
		if !ok || l.Kind != token.STRING {
			return "", false
		}
		s, e := strconv.Unquote(l.Value)
		return s, e == nil
	}
	for _, f := range files {
		n := f.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || n == "language.go" || n == "language_french.go" {
			continue
		}
		file, e := parser.ParseFile(set, n, nil, 0)
		if e != nil {
			t.Fatal(e)
		}
		ast.Inspect(file, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.BasicLit:
				if s, ok := value(x); ok {
					texts[s] = true
				}
			case *ast.ValueSpec:
				for i, v := range x.Values {
					if s, ok := value(v); ok && i < len(x.Names) && s != "" {
						constants[x.Names[i].Name] = append(constants[x.Names[i].Name], s)
					}
				}
			case *ast.CallExpr:
				f, ok := x.Fun.(*ast.Ident)
				if !ok || (f.Name != "tr" && f.Name != "userErrorf") {
					return true
				}
				at := set.Position(x.Pos())
				if s, ok := value(x.Args[0]); ok {
					needed[s] = at
				} else if id, ok := x.Args[0].(*ast.Ident); ok {
					named = append(named, use{id.Name, at})
				} else {
					t.Errorf("%v: text must be a constant", at)
				}
			}
			return true
		})
	}
	for _, u := range named {
		if len(constants[u.name]) == 0 {
			t.Errorf("%v: no constant %s", u.at, u.name)
		}
		for _, s := range constants[u.name] {
			needed[s] = u.at
		}
	}
	if len(needed) < 80 {
		t.Fatalf("only %d texts found", len(needed))
	}
	for s, at := range needed {
		if french[s] == "" {
			t.Errorf("%v: no French for %q", at, s)
		}
	}
	verbs := regexp.MustCompile(`%.`)
	for en, fr := range french {
		if !texts[en] {
			t.Errorf("unused translation: %q", en)
		}
		if a, b := verbs.FindAllString(en, -1), verbs.FindAllString(fr, -1); strings.Join(a, "") != strings.Join(b, "") {
			t.Errorf("%q and %q take different values", en, fr)
		}
	}
}
