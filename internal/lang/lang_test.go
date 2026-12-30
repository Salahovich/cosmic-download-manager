package lang

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	open  = "\u2068"
	close = "\u2069"
)

func TestSay(t *testing.T) {
	host := open + "example.com" + close
	for text, want := range map[string]string{
		"Try again.":                             "أعد المحاولة.",
		"example.com does not answer.":           "\u200f" + host + " لا يستجيب.",
		"Asked for 1 download":                   "طلب تنزيلًا واحدًا",
		"Asked for 2 downloads":                  "طلب تنزيلين",
		"Asked for 3 downloads":                  "طلب " + open + "3" + close + " تنزيلات",
		"Asked for 11 downloads":                 "طلب " + open + "11" + close + " تنزيلًا",
		"Asked for 100 downloads":                "طلب " + open + "100" + close + " تنزيل",
		"Could not find example.com. Try again.": "تعذّر العثور على " + host + ". أعد المحاولة.",
		"Cosmic cannot read this torrent: this torrent has no files.": "لا يستطيع Cosmic قراءة هذا التورنت: " + open + "لا ملفات في هذا التورنت" + close + ".",
		// The name of a file can look like the end of a sentence.
		"Could not find Mr. Robot.mkv.": "تعذّر العثور على " + open + "Mr. Robot.mkv" + close + ".",
		"Something from Windows":        "Something from Windows",
		"":                              "",
	} {
		if got := Say("ar", text); got != want {
			t.Errorf("%q became %q, want %q", text, got, want)
		}
		if got := Say("en", text); got != text {
			t.Errorf("%q changed in English: %q", text, got)
		}
	}
	if got := Say("ar", "a.zip\nTry again."); got != "a.zip\nأعد المحاولة." {
		t.Errorf("two lines became %q", got)
	}
}

// Agents and logs read English, so what is only for them needs no translation.
var forOthers = []string{
	"agent/server.go", "agent/facts.go", "agent/message.go", "agent/tools.go", "agent/wait.go",
	"app/agents.go", "app/agentwants.go", "browser/bridge.go", "door/", "fake/", "structure/", "store/",
}

var (
	sentence = regexp.MustCompile(`^[A-Z\x00].* .*[a-z)\x00][.?!:]( \x00)?$`)
	english  = regexp.MustCompile(`\b(the|is|are|to|of|you|your|this|it|not|and|again)\b`)
	verb     = regexp.MustCompile(`%[a-z]`)
)

// textOf puts a sign in the place of each value.
func textOf(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			text, err := strconv.Unquote(e.Value)
			return verb.ReplaceAllString(text, "\x00"), err == nil
		}
	case *ast.BinaryExpr:
		left, first := textOf(e.X)
		right, second := textOf(e.Y)
		return left + right, e.Op == token.ADD && (first || second)
	}
	return "\x00", false
}

func TestEverySentenceHasAnArabicOne(t *testing.T) {
	found := 0
	err := filepath.WalkDir("..", func(name string, _ fs.DirEntry, err error) error {
		name = strings.TrimPrefix(filepath.ToSlash(name), "../")
		if err != nil || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			slices.ContainsFunc(forOthers, func(other string) bool { return strings.HasPrefix(name, other) }) {
			return err
		}
		files := token.NewFileSet()
		file, err := parser.ParseFile(files, filepath.Join("..", name), nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			e, ok := node.(ast.Expr)
			if !ok {
				return true
			}
			text, ok := textOf(e)
			if !ok {
				return true
			}
			if text = strings.TrimSpace(text); sentence.MatchString(text) {
				found++
				if said := Say("ar", strings.ReplaceAll(text, "\x00", "7")); english.MatchString(said) {
					t.Errorf("%s:%d: no translation in ar/engine.json for %q, only %q", name, files.Position(e.Pos()).Line, text, said)
				}
			}
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found < 100 {
		t.Errorf("only %d sentences were found", found)
	}
}
