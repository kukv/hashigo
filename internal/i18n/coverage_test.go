package i18n_test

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

	"golang.org/x/text/language"

	"github.com/kukv/hashigo/internal/i18n"
)

// messageIDShape は、メッセージ ID とみなす文字列リテラルの形。
// ID は T/Tf/Tn の引数だけでなく、validator.add や doctor の line などの
// 関数に文字列として渡されたり、msgError に入ったりするので、呼び出しの形ではなく
// リテラルそのものの形で拾う。
var messageIDShape = regexp.MustCompile(`^(config|cli|supervisor|doctor|platform|driver)\.[a-z0-9_.]+$`)

// notMessageIDs は、ID の形に見えるが ID ではない文字列リテラル。
// 増やすときは、本当に ID でないことを確かめてから足す。
var notMessageIDs = []string{
	"config.yaml", // 設定ファイルの名前（internal/config/search.go）
}

var japaneseChar = regexp.MustCompile(`[ぁ-んァ-ン一-龥]`)

// productionLiterals は ../../internal と ../../cmd の本番コード（_test.go 以外）にある
// 文字列リテラルを、ファイルごとに返す。internal/testutil は含めない。
func productionLiterals(t *testing.T) map[string][]string {
	t.Helper()

	literals := map[string][]string{}
	fset := token.NewFileSet()
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if filepath.ToSlash(path) == "../../internal/testutil" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Errorf("%s: cannot unquote %s: %v", fset.Position(lit.Pos()), lit.Value, err)
					return true
				}
				literals[path] = append(literals[path], s)
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	if len(literals) == 0 {
		t.Fatal("no production Go files found: the walk roots are wrong")
	}
	return literals
}

func TestEveryIDInSourceIsInCatalog(t *testing.T) {
	i18n.SetLanguage(language.English)
	t.Cleanup(func() { i18n.SetLanguage(language.English) })

	ids := i18n.IDs()
	for path, lits := range productionLiterals(t) {
		for _, s := range lits {
			if messageIDShape.MatchString(s) && !slices.Contains(notMessageIDs, s) && !slices.Contains(ids, s) {
				t.Errorf("%s: message ID %q is not in the English catalog", path, s)
			}
		}
	}
}

func TestNoJapaneseLiteralsInProductionCode(t *testing.T) {
	for path, lits := range productionLiterals(t) {
		for _, s := range lits {
			if japaneseChar.MatchString(s) {
				t.Errorf("%s: Japanese string literal %q (move it to the catalog)", path, s)
			}
		}
	}
}
