// Copyright (C) 2026 crawter
// All rights reserved.

package diagnostics

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// TestFrontendContentBoundary covers only the composed front end. Authored
// content and the simulation/campaign implementations have separate owners.
func TestFrontendContentBoundary(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	paths := []string{"cmd/tbtd", "internal/tbtd/session", "internal/tbtd/persistence", "internal/tbtd/desktop", "internal/tbtd/diagnostics", "internal/tbtd/platform", "internal/tbtd/settings"}
	identities := regexp.MustCompile(`\b(?:LOC|ENC|ANC|D|EM|G|OBJ|CON|TXT|ART|AN|MUS|AMB)-(?:[A-Z0-9]+-)*(?:HO[S]|CH[U]|MI[N]|IN[S])(?:-[A-Z0-9]+)*\b|\b(?:ENC|ANC)-PRO-[0-9]+\b|\bNAR-[0-9]+\b|\b(?:END|ANC-(?:END)|TXT-END|ART-END|CAP-END)-(?:REVIEW|CONSENT|DEATH|HELL|CEREMONY|TABLEAU)\b|\bCHR-(?:GRI|NIN|SAV|VER|POT|BLA|LEV|SAT)\b|\b(?:EN-(?:TRE)|TUT-(?:SOURCE)|CAP-SOURCE-[A-Z]+|CAP-TREND-[A-Z]+)\b`)
	visited := 0

	for _, path := range paths {
		err := filepath.WalkDir(filepath.Join(root, filepath.FromSlash(path)), func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || filepath.Ext(name) != ".go" {
				return nil
			}
			data, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			visited++
			checkFrontendSource(t, name, data, identities)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	if visited == 0 {
		t.Fatal("front-end source inventory was empty")
	}
}

func checkFrontendSource(t *testing.T, name string, data []byte, identities *regexp.Regexp) {
	t.Helper()
	if strings.ContainsFunc(string(data), func(character rune) bool { return unicode.Is(unicode.Cyrillic, character) }) {
		t.Errorf("%s contains incompatible language text", name)
	}
	if found := identities.Find(data); found != nil {
		t.Errorf("%s contains retired content identity %q", name, found)
	}
	positions := token.NewFileSet()
	file, err := parser.ParseFile(positions, name, data, 0)
	if err != nil {
		t.Fatal(err)
	}
	imports := make(map[string]string)
	for _, spec := range file.Imports {
		importPath, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr != nil {
			t.Fatal(unquoteErr)
		}
		alias := path.Base(importPath)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		imports[alias] = importPath
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.Ident:
			switch value.Name {
			case "RussianText", "LoadRussian", "LoadServiceBays", "ServiceBay", "NewWithScenes", "PermitReviewTarget":
				t.Errorf("%s: retired front-end dependency %s", positions.Position(value.Pos()), value.Name)
			}
		case *ast.SelectorExpr:
			qualifier, ok := value.X.(*ast.Ident)
			if !ok {
				break
			}
			path := imports[qualifier.Name]
			retired := (strings.HasSuffix(path, "/content") && value.Sel.Name == "LoadCampaign") ||
				(strings.HasSuffix(path, "/simulation") && value.Sel.Name == "NewWorld") ||
				(strings.HasSuffix(path, "/session") && value.Sel.Name == "New")
			if retired {
				t.Errorf("%s: retired constructor %s.%s", positions.Position(value.Pos()), qualifier.Name, value.Sel.Name)
			}
		case *ast.FuncDecl:
			if file.Name.Name == "session" && value.Recv == nil && value.Name.Name == "New" {
				t.Errorf("%s: session constructor must require level content", positions.Position(value.Pos()))
			}
		}
		return true
	})
}
