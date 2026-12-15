// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"
	"unicode/utf8"
)

// internalModule is permitted only as a Go import, never as shipped identity.
const internalModule = "too-" + "broke-" + "to-" + "die"

var (
	retiredIdentity = regexp.MustCompile(`\b(?:HO[S]|CH[U]|MI[N]|IN[S])\b|\b(?:ART|AN|VOC)-(?:CHR-)?(?:GR[I]|NI[N]|SA[V]|VE[R]|PO[T]|BL[A]|LE[V]|SA[T])(?:-[A-Z0-9]+)*\b|\b(?:ART-PRO-[0-9]+|ART-SET-(?:HELL|CER)|MUS-(?:PRO|FUNERAL|HELL|CEREMONY)|AMB-(?:HELL|CEREMONY))\b|\b(?:LOC|ENC|ANC|D|EM|G|CON|OBJ)-[A-Z0-9]+(?:-[A-Z0-9]+)*\b|\b(?:TXT|DLG|ART|AN|MUS|AMB|SFX|CAP)-(?:[A-Z0-9]+-)*(?:HO[S]|CH[U]|MI[N]|IN[S])(?:-[A-Z0-9]+)*\b|\bNAR-[0-9]+\b|\bDLG-NAR[0-9]+(?:-[A-Z0-9]+)*\b|\bTXT-(?:OBJECTIVE-(?:99|100)|CONSENT(?:-[A-Z0-9]+)*)\b|\b(?:END|TXT-END|TXT-ENDING|ART-END|CAP-END)-(?:REVIEW|CONSENT|DEATH|HELL|CEREMONY|TABLEAU)\b|\bCHR-(?:GRI|NIN|SAV|VER|POT|BLA|LEV|SAT)\b|\b(?:EN-TR[E]|TUT-SOURC[E]|CAP-SOURCE-[A-Z]+|CAP-TREND-[A-Z]+)\b`)
	retiredProduct  = regexp.MustCompile(`(?i)\b(?:too[ -]?broke[ -]?to[ -]?die|morrow[m]olt|gri[s]ha)\b`)
	retiredPath     = regexp.MustCompile(`(?i)content/(?:data/(?:ru-[^/ ]+\.json|campaign\.json|encounters/|bosses/(?:church|hospital|institute|ministry)\.json)|catalogue/(?:characters|environments|animations|interface)\.json)`)
)

func TestShippedContentIdentity(t *testing.T) {
	root := os.DirFS(filepath.Join("..", "..", ".."))

	findings, err := scanContentIdentity(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, finding := range findings {
		t.Error(finding)
	}
}

func TestIdentityScanner(t *testing.T) {
	cyrillic := string(rune(0x042f))
	institution := "HO" + "S"
	ending := "END-" + "TABLEAU"
	foreignTitle := strings.Join([]string{"Too", "Broke", "To", "Die"}, " ")
	cases := []struct {
		name string
		path string
		data string
		fail bool
	}{
		{name: "internal imports", path: "nested/source.go", data: "package source\nimport _ " + strconv.Quote(internalModule+"/internal/tbtd/content")},
		{name: "retained progress operation", path: "nested/source.go", data: "package source\nimport session " + strconv.Quote(internalModule+"/internal/tbtd/session") + "\nvar operation = session.LoadCampaign"},
		{name: "package names and families", path: "nested/source.go", data: "package tbtd\nconst name = `The Last Receipt TXT-STATE-PENDING TXT-LANTERN-QUAY-RECEIPT SUP UTL RES PRV END`"},
		{name: "English content", path: "content/catalogue/en/levels/vault.json", data: `{"text":"Sol hears a knock. Prior clearance retained.","id":"TXT-VAULT-DOCUMENT"}`},
		{name: "current dialogue and objectives", path: "content/catalogue/en/levels/lantern-quay.json", data: `{"entries":[{"id":"DLG-LANTERN-QUAY-WORKER-01"},{"id":"TXT-OBJECTIVE-FREIGHT"}]}`},
		{name: "legitimate emergency prop", path: "content/data/assets/props.json", data: `{"id":"prop-emergency-release","level":"pier-nine"}`},
		{name: "binary payload without identity", path: "content/exports/payload.bin", data: "\xff\xfe\x00\x01"},
		{name: "incidental binary code points", path: "content/exports/payload.bin", data: "\xff\x00" + cyrillic},
		{name: "documentation excluded", path: "docs/history.go", data: institution + " " + cyrillic},
		{name: "nested institution", path: "content/nested/unknown.json", data: `{"id":"` + institution + `"}`, fail: true},
		{name: "institution in prose", path: "content/notice.txt", data: "Visit " + institution + " today.", fail: true},
		{name: "institution in comment", path: "nested/source.go", data: "package source\n// " + institution + " office", fail: true},
		{name: "principal animation", path: "content/catalogue/assets.json", data: `{"id":"AN-` + "GR" + `I-RUN"}`, fail: true},
		{name: "Go institution", path: "nested/source.go", data: "package source\nconst id = " + strconv.Quote(institution), fail: true},
		{name: "old campaign identity", path: "nested/source.go", data: "package source\nconst id = " + strconv.Quote("D-"+institution+"-SUP-01"), fail: true},
		{name: "old uppercase grammar", path: "content/data/deep/new.json", data: `{"id":"` + "ENC-" + `ANY-01"}`, fail: true},
		{name: "old asset record", path: "content/catalogue/deep/assets.json", data: `{"id":"ART-` + institution + `-BACK"}`, fail: true},
		{name: "old asset export", path: "content/catalogue/exports.json", data: `{"export_path":"content/images/` + ending + `.png"}`, fail: true},
		{name: "old ending", path: "content/data/deep/ending.json", data: `{"id":"` + ending + `"}`, fail: true},
		{name: "old narrative", path: "content/data/deep/story.json", data: `{"id":"` + "NAR-" + `01"}`, fail: true},
		{name: "old narrative dialogue", path: "content/catalogue/deep/dialogue.json", data: `{"id":"DLG-` + `NAR01-NIN-01"}`, fail: true},
		{name: "old final objective", path: "content/catalogue/deep/interface.json", data: `{"id":"TXT-OBJECTIVE-` + `100"}`, fail: true},
		{name: "old prerequisite objective", path: "content/catalogue/deep/interface.json", data: `{"id":"TXT-OBJECTIVE-` + `99"}`, fail: true},
		{name: "old consent", path: "content/catalogue/deep/interface.json", data: `{"id":"TXT-` + `CONSENT"}`, fail: true},
		{name: "old consent warning", path: "content/catalogue/deep/interface.json", data: `{"id":"TXT-` + `CONSENT-WARN"}`, fail: true},
		{name: "old dialogue in Go", path: "nested/source.go", data: "package source\nconst id = " + strconv.Quote("DLG-"+"NAR01-NIN-01"), fail: true},
		{name: "old objective in Go", path: "nested/source.go", data: "package source\nconst id = " + strconv.Quote("TXT-OBJECTIVE-"+"100"), fail: true},
		{name: "old consent in Go", path: "nested/source.go", data: "package source\nconst id = " + strconv.Quote("TXT-"+"CONSENT"), fail: true},
		{name: "escaped old objective JSON", path: "content/catalogue/deep/interface.json", data: `{"id":"TXT-OBJECTIVE-\` + `u003100"}`, fail: true},
		{name: "old shipped path", path: "content/data/" + "ru-interface.json", data: `{}`, fail: true},
		{name: "old binary asset path", path: "content/images/" + "LOC-" + institution + ".png", data: string([]byte{0xff, 0xfe}), fail: true},
		{name: "old path in record", path: "content/catalogue/exports.json", data: `{"source":"content/data/` + `encounters/hospital.json"}`, fail: true},
		{name: "old product", path: "content/title.txt", data: foreignTitle, fail: true},
		{name: "old profile as shipped identity", path: "content/profile.txt", data: internalModule, fail: true},
		{name: "old title in Go", path: "nested/source.go", data: "package source\nconst title = " + strconv.Quote(foreignTitle), fail: true},
		{name: "Cyrillic content", path: "content/catalogue/deep/text.txt", data: cyrillic, fail: true},
		{name: "Cyrillic source", path: "nested/source.go", data: "package source\nconst text = " + strconv.Quote(cyrillic), fail: true},
		{name: "escaped Cyrillic JSON", path: "content/catalogue/deep/text.json", data: `{"text":"\` + `u042f"}`, fail: true},
		{name: "escaped Cyrillic Go", path: "nested/source.go", data: "package source\nconst text = \"\\" + "u042f\"", fail: true},
		{name: "escaped old identity", path: "nested/source.go", data: "package source\nconst text = \"\\x48" + "OS\"", fail: true},
		{name: "retired constructor", path: "nested/source.go", data: "package source\nfunc " + "Load" + "Russian() {}", fail: true},
		{name: "unlisted large content", path: "content/deep/large.txt", data: strings.Repeat(" ", 1<<20) + cyrillic, fail: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			files := fstest.MapFS{test.path: &fstest.MapFile{Data: []byte(test.data)}}

			findings, err := scanContentIdentity(files)
			if err != nil {
				t.Fatal(err)
			}

			if (len(findings) != 0) != test.fail {
				t.Fatalf("findings = %v; want contamination %v", findings, test.fail)
			}
		})
	}
}

func TestIdentityScannerFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name string
		path string
		data string
		mode fs.FileMode
	}{
		{name: "invalid source", path: "source.go", data: "not Go"},
		{name: "invalid content", path: "content/catalogue/broken.json", data: "{"},
		{name: "invalid UTF8 JSON", path: "content/catalogue/broken.json", data: "{\"text\":\"\xff\"}"},
		{name: "invalid UTF8 text", path: "content/nested/notice.txt", data: "\xff"},
		{name: "invalid UTF8 Markdown", path: "content/nested/notice.md", data: "\xff"},
		{name: "unfinished content array", path: "content/catalogue/broken.json", data: `{"entries":["English text"`},
		{name: "trailing content value", path: "content/catalogue/broken.json", data: `{} {}`},
		{name: "symlink", path: "content/linked.txt", data: "outside", mode: fs.ModeSymlink},
	} {
		t.Run(test.name, func(t *testing.T) {
			files := fstest.MapFS{test.path: &fstest.MapFile{Data: []byte(test.data), Mode: test.mode}}

			_, err := scanContentIdentity(files)

			if err == nil {
				t.Fatal("uninspected content was accepted")
			}
		})
	}
}

func scanContentIdentity(filesystem fs.FS) ([]string, error) {
	var findings []string
	err := fs.WalkDir(filesystem, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if name == ".git" || name == "docs" {
				return fs.SkipDir
			}
			return nil
		}
		shipped := strings.HasPrefix(name, "content/")
		if !shipped && path.Ext(name) != ".go" {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s: identity scan refuses an uninspected symlink", name)
		}
		data, err := fs.ReadFile(filesystem, name)
		if err != nil {
			return err
		}
		found, err := inspectContentIdentity(name, data)
		if err != nil {
			return err
		}
		findings = append(findings, found...)
		return nil
	})
	return findings, err
}

func inspectContentIdentity(name string, data []byte) ([]string, error) {
	var findings []string
	seen := make(map[string]bool)
	report := func(reason string) {
		if !seen[reason] {
			findings = append(findings, name+": "+reason)
			seen[reason] = true
		}
	}
	check := func(value string) {
		if retiredIdentity.MatchString(value) || retiredProduct.MatchString(value) || retiredPath.MatchString(value) {
			report("retired content identity")
		}
		if strings.ContainsFunc(value, func(character rune) bool { return unicode.Is(unicode.Cyrillic, character) }) {
			report("Cyrillic text")
		}
	}
	check(name)
	if path.Ext(name) == ".go" {
		positions := token.NewFileSet()
		file, err := parser.ParseFile(positions, name, data, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		masked := bytes.Clone(data)
		imports := make(map[token.Pos]bool)
		packages := make(map[string]string)
		for _, spec := range file.Imports {
			value, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, err
			}
			alias := path.Base(value)
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			packages[alias] = value
			if value == internalModule || strings.HasPrefix(value, internalModule+"/") {
				imports[spec.Path.Pos()] = true
				start, end := positions.Position(spec.Path.Pos()).Offset, positions.Position(spec.Path.End()).Offset
				for i := start; i < end; i++ {
					masked[i] = ' '
				}
			}
		}
		check(string(masked))
		ast.Inspect(file, func(node ast.Node) bool {
			switch value := node.(type) {
			case *ast.BasicLit:
				if (value.Kind == token.STRING || value.Kind == token.CHAR) && !imports[value.Pos()] {
					decoded, err := strconv.Unquote(value.Value)
					if err == nil {
						check(decoded)
					}
				}
			case *ast.Ident:
				switch value.Name {
				case "RussianText", "LoadRussian", "LoadServiceBays", "ServiceBay", "NewWithScenes", "NewWorld", "BossDefinitions", "FindBossDefinition", "NarrativeID", "EmergencyID":
					report("retired API " + value.Name)
				}
			case *ast.SelectorExpr:
				qualifier, ok := value.X.(*ast.Ident)
				if ok && strings.HasSuffix(packages[qualifier.Name], "/content") && value.Sel.Name == "LoadCampaign" {
					report("retired content constructor")
				}
			case *ast.FuncDecl:
				if file.Name.Name == "content" && value.Name.Name == "LoadCampaign" {
					report("retired content constructor")
				}
			}
			return true
		})
		return findings, nil
	}
	if utf8.Valid(data) {
		check(string(data))
	} else {
		// Binary exports are inspected by path; authored text must be inspectable.
		switch path.Ext(name) {
		case ".json", ".txt", ".md":
			return nil, fmt.Errorf("%s: identity scan refuses invalid UTF-8 text", name)
		}
	}
	if path.Ext(name) == ".json" {
		if !json.Valid(data) {
			return nil, fmt.Errorf("%s: identity scan refuses invalid JSON", name)
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		for {
			value, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if text, ok := value.(string); ok {
				check(text)
			}
		}
	}
	return findings, nil
}
