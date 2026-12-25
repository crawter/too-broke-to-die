// Copyright (C) 2026 crawter
// All rights reserved.

package receipt

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type imageClass string

const (
	runtimeImage   imageClass = "runtime"
	referenceImage imageClass = "reference-only"
)

func TestProductionDocuments(t *testing.T) {
	files := []string{"screenplay.md", "direction.md", "asset-schedule.md"}

	for _, file := range files {
		text := readDocument(t, file)

		if !strings.HasPrefix(text, "# The Last Receipt — ") {
			t.Errorf("%s does not use The Last Receipt as its title", file)
		}
		if file == "asset-schedule.md" && !strings.Contains(text, "SHA-256 of the processed PNG") {
			t.Error("asset schedule must specify SHA-256 of the processed PNG")
		}
	}
}

func TestCampaignScenesAndDisclosure(t *testing.T) {
	screenplay := readDocument(t, "screenplay.md")
	direction := readDocument(t, "direction.md")
	levels := campaignLevels()
	sections := []int{3, 3, 3, 2, 3, 2, 2, 2, 3, 3}

	for _, text := range []string{screenplay, direction} {
		previous := -1
		for i, level := range levels {
			marker := fmt.Sprintf("### L%d — ", i+1)
			position := strings.Index(text, marker)
			if position <= previous {
				t.Fatalf("level %s absent or out of order", level)
			}
			end := len(text)
			if next := strings.Index(text[position+len(marker):], "\n### L"); next >= 0 {
				end = position + len(marker) + next
			}
			section := text[position:end]
			if !strings.Contains(section, "(`"+level+"`)") {
				t.Errorf("level %s missing its canonical ID", level)
			}
			for scene := 1; scene <= sections[i]; scene++ {
				if !strings.Contains(section, fmt.Sprintf("L%d-S%d ", i+1, scene)) {
					t.Errorf("level %s missing playable scene %d", level, scene)
				}
			}
			previous = position
		}
	}

	for _, text := range []string{screenplay, direction} {
		for _, required := range []string{
			"Sol remembers her decision throughout",
			"The knock is Sol's perception, never independent evidence",
			"Regeneration is the only objective extraordinary event",
			"its cause is unknown",
			"The ignition cause was never established",
			"The historical gate stays shut in every frame",
			"Save the proof before regenerating.",
			"no epilogue",
			"rejects further mutation",
		} {
			if !strings.Contains(text, required) {
				t.Errorf("missing disclosure/gameplay constraint %q", required)
			}
		}
	}
	for _, required := range []string{
		"preserving its binding English dialogue and receipts verbatim",
		"K5 before K6", "K7 then K8", "K10 then K11", "K12 then K13", "K15 then K16", "K17",
		"Ansel does not react", "never Hale", "no reverb implying an entity",
		"audio muted", "colour alone", "two-to-three-line dialogue", "seven-ticket ledger",
		"Lamplit gouache", "all 16 socket masks", "never mirrored", "1280x720",
		"Master, music and SFX", "one knock, pause, two knocks, dry, identical in L4 and L9",
		"Only the world is magnified, by a factor of 2.25", "All atmosphere belongs to the game",
		"No pure green appears in the subject", "The background is never magenta", "Noto Sans",
	} {
		if !strings.Contains(direction, required) {
			t.Errorf("direction lacks %q", required)
		}
	}
}

func TestEvidenceRegisterOrderAndWarrants(t *testing.T) {
	text := readDocument(t, "screenplay.md")
	levels := []string{
		"lantern-quay", "lantern-quay", "brass-stairs", "brass-stairs", "tally-loft", "tally-loft",
		"pier-nine", "pier-nine", "counting-house-gate", "suture-annex", "suture-annex",
		"drowned-pumps", "drowned-pumps", "counting-house-hall", "vault", "vault", "vault",
	}

	var entries []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| K") {
			entries = append(entries, line)
		}
	}

	if len(entries) != 17 {
		t.Fatalf("got %d evidence entries, want 17", len(entries))
	}
	for i, entry := range entries {
		prefix := fmt.Sprintf("| K%d | %s | ", i+1, levels[i])
		if !strings.HasPrefix(entry, prefix) {
			t.Errorf("evidence entry %d has wrong order or level: %s", i+1, entry)
		}
	}
	for _, required := range []string{
		"Tally partial list and count of 61 are testimony, not proof of cause",
		"Subjective knock perceived by Sol, never independent evidence",
		"Plate: clearance 02:13 and emergency opening by Varga 02:24",
		"The clock does not certify truth, signature, consent or ignition cause",
		"The declaration is responsibility acknowledged, not recovered memory",
		"o-vault-documents", "o-vault-declaration", "t-closing-seal", "ending-dispute-registered",
		"Following is permitted only in active `t-passage-pier` and `t-passage-gate` attempts",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("screenplay lacks evidence warrant %q", required)
		}
	}
}

func TestBindingDialogueAndReceipts(t *testing.T) {
	text := readDocument(t, "screenplay.md")
	want := strings.Split(strings.TrimSpace(bindingDialogue), "\n")

	var got []string
	for _, line := range strings.Split(text, "\n") {
		for _, speaker := range []string{"WORKER", "SOL", "CLERK", "ROOK", "WREN", "ANSEL", "THESSALY", "OPERATOR", "HALE", "GUARD"} {
			if strings.HasPrefix(line, speaker+": ") {
				got = append(got, line)
			}
		}
	}

	if !slices.Equal(got, want) {
		for i := range max(len(got), len(want)) {
			if i >= len(got) || i >= len(want) {
				t.Fatalf("got %d binding lines, want %d", len(got), len(want))
			}
			if got[i] != want[i] {
				t.Errorf("binding line %d:\ngot  %s\nwant %s", i+1, got[i], want[i])
			}
		}
	}
	for _, receipt := range []string{
		"FREIGHT DELIVERED. Fee approved. Loan deduction recorded. Witness: Varga. Cross-reference: Pier Nine clearance.",
		"PASSAGE CERTIFIED. Filing witness: Sol Varga. Pier Nine reference retained.",
		"DISPUTE REGISTERED. Pier Nine transfer stayed pending inquiry. Prior clearance retained. Filing witness: Sol Varga. Licence review referred. Duplicate issued to the cooperative.",
		"BRASS STAIRS HOIST OFFICE — Stair-lift continuity test. Seat a graft collar in the receiving cradle to close the contact, then operate the switch. Rail cart release follows the test. Fee paid by the hoist office on the certified receipt.",
		"CLEARANCE FILED 02:13 — VARGA", "EMERGENCY OPEN 02:24 — VARGA",
	} {
		if !strings.Contains(text, "> "+receipt) {
			t.Errorf("missing verbatim runtime card text %q", receipt)
		}
	}
}

func readDocument(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func campaignLevels() []string {
	return []string{
		"lantern-quay", "brass-stairs", "tally-loft", "pier-nine", "counting-house-gate",
		"suture-annex", "drowned-pumps", "counting-house-hall", "vault", "closing-seal",
	}
}

const (
	styleAnchor     = "concept-quay-l1"
	paintBatchLimit = 24
	inventoryHeader = "| ID | Path | Logical px | Place | Binding keys | Role | Background | References | Batch | Subject and treatment |"
)

var (
	pictureIDPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	bindingKeyPattern = regexp.MustCompile(`^(ART-(WORLD|OBJECT|UI)|TXT|REF)-[A-Z0-9]+(-[A-Z0-9]+)*$`)
)

type picture struct {
	class      imageClass
	places     []string
	keys       []string
	references map[string]string
	batch      int
}

type pictureBinding struct {
	place string
	key   string
}

func TestImageInventory(t *testing.T) {
	text := readDocument(t, "asset-schedule.md")
	classes := catalogueImageClasses(t)

	bindings, err := validateInventory(text, classes)
	if err != nil {
		t.Fatal(err)
	}

	for _, required := range []struct {
		place string
		key   string
		id    string
	}{
		{place: "ui:title", key: "ART-UI-QUAY-BACKDROP", id: "bg-quay-back"},
		{place: "ui:title", key: "ART-UI-TITLE-DECK", id: "terrain-quay"},
		{place: "ui:title", key: "ART-UI-TITLE-CRATE", id: "item-crate-sealed"},
		{place: "ui:title", key: "ART-UI-TITLE-CONSOLE", id: "item-console-registry"},
		{place: "ui:content-notice", key: "ART-UI-QUAY-BACKDROP", id: "bg-quay-back"},
		{place: "ui:document-card", key: "ART-UI-CARD-PAPER", id: "ui-card-paper"},
		{place: "ui:ledger", key: "ART-UI-CARD-PAPER", id: "ui-card-paper"},
		{place: "ui:hud", key: "ART-UI-SOL-CORE", id: "char-sol-core"},
		{place: "ui:hud", key: "ART-UI-SOL-ARM", id: "char-sol-arm-tarnished"},
		{place: "ui:hud", key: "ART-UI-SOL-LEG", id: "char-sol-leg-tarnished"},
		{place: "ui:hud", key: "ART-UI-TALLY-PIP", id: "item-tally-projectile"},
		{place: "ui:ending", key: "ART-UI-ENDING-BACKDROP", id: "bg-closing-seal-back"},
		{place: "ui:ending", key: "ART-UI-ENDING-TERMINAL", id: "item-terminal-seal"},
		{place: "suture-annex", key: "ART-OBJECT-NURSE", id: "char-annex-nurse"},
		{place: "vault", key: "ART-OBJECT-ARCHIVE-READER", id: "item-archive-reader"},
		{place: "closing-seal", key: "ART-OBJECT-CERTIFICATION-TERMINAL", id: "item-terminal-seal"},
		{place: "tally-loft", key: "ART-OBJECT-CERTIFICATION-TERMINAL", id: "item-terminal-seal"},
		{place: "pier-nine", key: "ART-OBJECT-HISTORICAL-GATE-CLOSED", id: "item-gate-pier"},
		{place: "pier-nine", key: "ART-OBJECT-SERVICE-GATE-OPEN", id: "item-gate-service-pier"},
		{place: "counting-house-gate", key: "ART-OBJECT-SERVICE-GATE-OPEN", id: "item-gate-service-pier"},
	} {
		if got := bindings[pictureBinding{place: required.place, key: required.key}]; got != required.id {
			t.Errorf("%s/%s selects %q, want %q", required.place, required.key, got, required.id)
		}
	}
}

func TestScheduledStyleAnchorPreservesSourcePixels(t *testing.T) {
	lines := strings.Split(readDocument(t, "asset-schedule.md"), "\n")
	header := slices.Index(lines, inventoryHeader)
	if header < 0 || header+2 >= len(lines) {
		t.Fatal("missing first picture inventory row")
	}
	fields := strings.Split(lines[header+2], "|")
	if len(fields) < 3 || strings.TrimSpace(fields[1]) != styleAnchor {
		t.Fatal("first picture inventory row must describe the style anchor")
	}
	name := strings.TrimSpace(fields[2])
	root, err := os.OpenRoot(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})

	source, err := os.ReadFile(filepath.Join("testdata", "quay-style-anchor-source.png"))
	if err != nil {
		t.Fatal(err)
	}

	// Digest of the original PNG in the Lantern Quay painting receipt.
	const wantSourceSHA256 = "cf6754b53095ce9c72954cfe7cb18ddfb9e50d0dfbc127c1e0d4014251a3ae74"
	digest := sha256.Sum256(source)
	if got := hex.EncodeToString(digest[:]); got != wantSourceSHA256 {
		t.Fatalf("original style anchor SHA-256 = %s; want %s", got, wantSourceSHA256)
	}

	original, err := png.Decode(bytes.NewReader(source))
	if err != nil {
		t.Fatalf("decode original style anchor: %v", err)
	}

	data, err := root.ReadFile(filepath.FromSlash(name))
	if err != nil {
		t.Fatalf("read scheduled picture %q: %v", name, err)
	}
	processed, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode scheduled picture %q as PNG: %v", name, err)
	}

	// This opaque source is below the export cap; re-encoding may change the
	// PNG bytes but must not move, resize, or alter any pixel of the frame.
	bounds := original.Bounds()
	if processed.Bounds() != bounds {
		t.Fatalf("processed style anchor bounds = %v; want %v", processed.Bounds(), bounds)
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			sr, sg, sb, sa := original.At(x, y).RGBA()
			pr, pg, pb, pa := processed.At(x, y).RGBA()
			if pr != sr || pg != sg || pb != sb || pa != sa {
				t.Fatalf("processed style anchor differs from the original at (%d, %d)", x, y)
			}
		}
	}
}

func TestScheduledPictureDelivery(t *testing.T) {
	text := readDocument(t, "asset-schedule.md")
	if _, err := validateInventory(text, catalogueImageClasses(t)); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(filepath.Join("..", "..", "content", "art"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})

	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		t.Fatal(err)
	}

	files := make(map[string]fs.DirEntry, len(entries))
	for _, entry := range entries {
		files[entry.Name()] = entry
	}
	lines := strings.Split(text, "\n")
	start := slices.Index(lines, inventoryHeader)
	count := 0
	for _, line := range lines[start+2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		count++
		fields := strings.Split(line, "|")
		pictureName := filepath.Base(filepath.FromSlash(strings.TrimSpace(fields[2])))
		sidecarName := strings.TrimSuffix(pictureName, ".png") + ".json"
		pngEntry, sidecarEntry := files[pictureName], files[sidecarName]
		delete(files, pictureName)
		delete(files, sidecarName)
		if pngEntry == nil || !pngEntry.Type().IsRegular() {
			t.Errorf("expected regular file content/art/%s", pictureName)
		}
		if sidecarEntry == nil || !sidecarEntry.Type().IsRegular() {
			t.Errorf("expected regular file content/art/%s", sidecarName)
			continue
		}
		width, height, _ := strings.Cut(strings.TrimSpace(fields[3]), "×")
		logicalWidth, _ := strconv.Atoi(width)
		logicalHeight, _ := strconv.Atoi(height)
		background, cutout := strings.CutPrefix(strings.TrimSpace(fields[7]), "cut-out ")
		if !cutout {
			background = ""
		}
		checkScheduledSidecar(t, root, sidecarName, logicalWidth, logicalHeight, cutout, background)
	}
	const scheduledPictureCount = 64
	if count != scheduledPictureCount {
		t.Errorf("schedule lists %d pictures; want %d", count, scheduledPictureCount)
	}
	for _, entry := range entries {
		if _, stray := files[entry.Name()]; stray {
			t.Errorf("unexpected entry content/art/%s", entry.Name())
		}
	}
}

func checkScheduledSidecar(t *testing.T, root *os.Root, name string, width, height int, cutout bool, background string) {
	t.Helper()
	var metadata struct {
		Cutout        *bool  `json:"cutout"`
		Background    string `json:"background"`
		LogicalWidth  int    `json:"logical_width"`
		LogicalHeight int    `json:"logical_height"`
	}

	data, err := root.ReadFile(name)
	if err != nil {
		t.Errorf("read sidecar %s: %v", name, err)
		return
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		t.Errorf("decode sidecar %s: %v", name, err)
		return
	}

	if metadata.Cutout == nil || *metadata.Cutout != cutout {
		t.Errorf("%s: expected explicit cutout=%t", name, cutout)
	}
	if metadata.Background != background || metadata.LogicalWidth != width || metadata.LogicalHeight != height {
		t.Errorf("%s: got background %q and %dx%d; want %q and %dx%d", name,
			metadata.Background, metadata.LogicalWidth, metadata.LogicalHeight, background, width, height)
	}
}

func TestAuthoredObjectsHaveScheduledPresentation(t *testing.T) {
	text := readDocument(t, "asset-schedule.md")
	classes := catalogueImageClasses(t)
	drawn := map[string]bool{
		"TXT-LANTERN-QUAY-STRAP": true, "TXT-LANTERN-QUAY-PAD": true,
		"TXT-DROWNED-PUMPS-PAD": true, "TXT-PIER-NINE-REFUGE": true,
		"TXT-COUNTING-HOUSE-GATE-REFUGE": true,
	}

	bindings, err := validateInventory(text, classes)
	if err != nil {
		t.Fatal(err)
	}

	for _, level := range campaignLevels() {
		var source struct {
			Level struct {
				Objects []struct {
					Presentation string `json:"presentation"`
				} `json:"objects"`
			} `json:"level"`
		}
		readJSONDocument(t, filepath.Join("..", "..", "content", "data", "levels", level+".json"), &source)
		if len(source.Level.Objects) == 0 {
			t.Fatalf("%s has no authored objects to check", level)
		}
		for _, object := range source.Level.Objects {
			bound := bindings[pictureBinding{place: level, key: object.Presentation}] != ""
			if drawn[object.Presentation] {
				if bound || !strings.Contains(text, "`"+object.Presentation+"`") {
					t.Errorf("%s/%s must be documented as game-drawn, not bound to a picture", level, object.Presentation)
				}
			} else if !bound {
				t.Errorf("%s/%s has no picture binding", level, object.Presentation)
			}
		}
	}
}

func TestInventoryRejectsIncompleteOrInvalidJobs(t *testing.T) {
	text := readDocument(t, "asset-schedule.md")
	classes := catalogueImageClasses(t)
	cases := []struct {
		name   string
		id     string
		old    string
		new    string
		remove bool
		want   string
	}{
		{name: "missing identity", id: "item-pickup-medical", remove: true, want: "missing picture item-pickup-medical"},
		{name: "empty identity", id: "bg-quay-back", old: "| bg-quay-back |", new: "|  |", want: "invalid or duplicate picture identity"},
		{name: "duplicate identity", id: "terrain-quay", old: "| terrain-quay |", new: "| bg-quay-back |", want: "invalid or duplicate picture identity"},
		{name: "reference packed as runtime", id: "char-sol-sheet", old: "| reference-only |", new: "| runtime |", want: "misclassified picture"},
		{name: "wrong path", id: "bg-quay-back", old: "content/art/bg-quay-back.png", new: "content/art/another.png", want: "invalid path"},
		{name: "invalid size", id: "bg-quay-back", old: "1920×720", new: "1920×0", want: "invalid logical size"},
		{name: "missing binding", id: "bg-quay-back", old: "ART-WORLD-BACKDROP, ART-UI-QUAY-BACKDROP", new: "", want: "invalid binding key"},
		{name: "magenta key", id: "terrain-quay", old: "#00FF00", new: "#FF00FF", want: "invalid background"},
		{name: "unknown level", id: "bg-quay-back", old: "lantern-quay, ui:title", new: "unknown-quay, ui:title", want: "unknown place"},
		{name: "wrong valid level", id: "concept-quay-l1", old: "| lantern-quay |", new: "| vault |", want: "first picture must be the Lantern Quay style anchor"},
		{name: "forward reference", id: "char-sol-core", old: "char-sol-sheet: identity and collar geometry", new: "char-sol-arm-tarnished: collar fit", want: "missing or non-earlier reference"},
		{name: "same-batch dependency", id: "char-sol-core", old: "char-sol-sheet: identity and collar geometry", new: "terrain-quay: ground scale", want: "missing or non-earlier reference"},
		{name: "missing dependency", id: "char-sol-core", old: "; char-sol-sheet: identity and collar geometry", new: "", want: "requires reference char-sol-sheet"},
		{name: "unknown reference", id: "char-sol-core", old: "char-sol-sheet: identity and collar geometry", new: "missing-anchor: identity", want: "missing or non-earlier reference"},
		{name: "missing style reference", id: "char-sol-core", old: "concept-quay-l1: style; ", new: "", want: "lacks its style reference"},
		{name: "invalid batch", id: "char-sol-core", old: "| 3 |", new: "| 0 |", want: "invalid batch"},
		{name: "not alone in first batch", id: "char-sol-sheet", old: "| 2 |", new: "| 1 |", want: "invalid batch"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			line, ok := inventoryLine(text, test.id)
			if !ok || (!test.remove && (test.old == "" || !strings.Contains(line, test.old))) {
				t.Fatal("mutation does not match the schedule row")
			}
			var mutated string
			if test.remove {
				mutated = strings.Replace(text, line+"\n", "", 1)
			} else {
				mutated = strings.Replace(text, line, strings.Replace(line, test.old, test.new, 1), 1)
			}

			_, err := validateInventory(mutated, classes)

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("invalid inventory: got %v, want %q", err, test.want)
			}
		})
	}
}

func TestInventoryCapsPaintBatches(t *testing.T) {
	text := readDocument(t, "asset-schedule.md")
	classes := catalogueImageClasses(t)
	anchor, ok := inventoryLine(text, styleAnchor)
	if !ok {
		t.Fatal("style anchor row not found")
	}
	var rows []byte
	for i := range 25 {
		rows = fmt.Appendf(rows, "\n| fixture-%d | content/art/fixture-%d.png | 1×1 | vault | REF-FIXTURE-%d | reference-only | cut-out #00FF00 | concept-quay-l1: style | 2 | Reference fixture |", i, i, i)
	}
	mutated := strings.Replace(text, anchor, anchor+string(rows), 1)

	_, err := validateInventory(mutated, classes)

	if err == nil || !strings.Contains(err.Error(), "batch 2 exceeds 24 pictures") {
		t.Errorf("oversized batch: got %v", err)
	}
}

func inventoryLine(text, id string) (string, bool) {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| "+id+" |") {
			return line, true
		}
	}
	return "", false
}

func catalogueImageClasses(t *testing.T) map[string]imageClass {
	t.Helper()
	var catalogue struct {
		Records []struct {
			ID     string
			Kind   string
			Status string
		} `json:"records"`
	}
	readJSONDocument(t, filepath.Join("..", "..", "content", "catalogue", "visuals.json"), &catalogue)
	classes := make(map[string]imageClass)
	for _, record := range catalogue.Records {
		class := runtimeImage
		if record.Kind == "reference" || record.Status == string(referenceImage) {
			class = referenceImage
		}
		classes[record.ID] = class
	}
	return classes
}

func readJSONDocument(t *testing.T, path string, result any) {
	t.Helper()
	if err := json.Unmarshal([]byte(readDocument(t, path)), result); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func validateInventory(text string, classes map[string]imageClass) (map[pictureBinding]string, error) {
	lines := strings.Split(text, "\n")
	start := slices.Index(lines, inventoryHeader)
	if start < 0 || start+2 >= len(lines) || !strings.HasPrefix(lines[start+1], "| --- |") {
		return nil, fmt.Errorf("missing picture inventory table")
	}
	levels := campaignLevels()
	screens := []string{"ui:title", "ui:content-notice", "ui:document-card", "ui:ledger", "ui:hud", "ui:ending"}
	seen := make(map[string]picture)
	bindings := make(map[pictureBinding]string)
	batches := make(map[int]int)
	lastBatch := 0
	for _, line := range lines[start+2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		fields := strings.Split(line, "|")
		if len(fields) != 12 || fields[0] != "" || fields[11] != "" {
			return nil, fmt.Errorf("picture must have ten columns: %s", line)
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		id := fields[1]
		if _, exists := seen[id]; !pictureIDPattern.MatchString(id) || exists {
			return nil, fmt.Errorf("invalid or duplicate picture identity %q", id)
		}
		row := picture{class: imageClass(fields[6]), keys: strings.Split(fields[5], ", "), references: make(map[string]string)}
		if (row.class != runtimeImage && row.class != referenceImage) || (classes[id] != "" && classes[id] != row.class) {
			return nil, fmt.Errorf("misclassified picture %s", id)
		}
		if fields[2] != "content/art/"+id+".png" {
			return nil, fmt.Errorf("%s has invalid path %q", id, fields[2])
		}
		width, height, ok := strings.Cut(fields[3], "×")
		if !ok || !positiveDecimal(width) || !positiveDecimal(height) {
			return nil, fmt.Errorf("%s has invalid logical size %q", id, fields[3])
		}
		for i, key := range row.keys {
			if !bindingKeyPattern.MatchString(key) || strings.HasPrefix(key, "REF-") != (row.class == referenceImage) || slices.Contains(row.keys[:i], key) {
				return nil, fmt.Errorf("%s has invalid binding key %q", id, key)
			}
		}
		opaque := id == styleAnchor || id == "ui-card-paper" || slices.Contains(row.keys, "ART-WORLD-BACKDROP")
		cutout := slices.Contains([]string{"cut-out #00FF00", "cut-out #FFFFFF", "cut-out #000000"}, fields[7])
		if (opaque && fields[7] != "opaque") || (!opaque && !cutout) {
			return nil, fmt.Errorf("%s has invalid background %q", id, fields[7])
		}
		if fields[10] == "" {
			return nil, fmt.Errorf("%s lacks a picture subject", id)
		}
		for _, place := range strings.Split(fields[4], ", ") {
			places := []string{place}
			if place == "campaign" {
				places = levels
			} else if !slices.Contains(levels, place) && !slices.Contains(screens, place) {
				return nil, fmt.Errorf("%s has unknown place %q", id, place)
			}
			for _, scope := range places {
				if slices.Contains(row.places, scope) {
					return nil, fmt.Errorf("%s repeats place %q", id, scope)
				}
				row.places = append(row.places, scope)
			}
		}
		batch, err := strconv.Atoi(fields[9])
		if err != nil || !positiveDecimal(fields[9]) || batch < lastBatch || batch > lastBatch+1 || (id != styleAnchor && batch == 1) {
			return nil, fmt.Errorf("%s has invalid batch %q", id, fields[9])
		}
		row.batch, lastBatch = batch, batch
		batches[batch]++
		if batches[batch] > paintBatchLimit {
			return nil, fmt.Errorf("batch %d exceeds %d pictures", batch, paintBatchLimit)
		}
		if len(seen) == 0 {
			if id != styleAnchor || row.class != referenceImage || !slices.Equal(row.places, []string{"lantern-quay"}) || fields[8] != "none" {
				return nil, fmt.Errorf("first picture must be the Lantern Quay style anchor with no dependencies")
			}
		} else if err := checkPictureReferences(id, fields[8], row, seen); err != nil {
			return nil, err
		}
		seen[id] = row
		if row.class == referenceImage {
			continue
		}
		for _, place := range row.places {
			for _, key := range row.keys {
				if strings.HasPrefix(key, "ART-UI-") && !strings.HasPrefix(place, "ui:") {
					continue
				}
				binding := pictureBinding{place: place, key: key}
				if previous := bindings[binding]; previous != "" {
					return nil, fmt.Errorf("%s and %s both supply %s/%s", previous, id, place, key)
				}
				bindings[binding] = id
			}
		}
	}
	if batches[1] != 1 {
		return nil, fmt.Errorf("batch 1 must contain only the style anchor")
	}
	for id := range classes {
		if _, ok := seen[id]; !ok {
			return nil, fmt.Errorf("missing picture %s", id)
		}
	}
	if err := checkCampaignPictures(bindings); err != nil {
		return nil, err
	}
	return bindings, nil
}

func positiveDecimal(text string) bool {
	number, err := strconv.Atoi(text)
	return err == nil && number > 0 && strconv.Itoa(number) == text
}

func checkPictureReferences(id, field string, row picture, seen map[string]picture) error {
	for _, reference := range strings.Split(field, "; ") {
		name, role, ok := strings.Cut(reference, ": ")
		anchor, exists := seen[name]
		if !ok || role == "" || !exists || anchor.batch >= row.batch || row.references[name] != "" {
			return fmt.Errorf("%s has missing or non-earlier reference %q", id, reference)
		}
		row.references[name] = role
	}
	if !strings.HasPrefix(row.references[styleAnchor], "style") {
		return fmt.Errorf("%s lacks its style reference", id)
	}
	for _, required := range rigReferences(id) {
		if row.references[required] == "" {
			return fmt.Errorf("%s requires reference %s", id, required)
		}
	}
	return nil
}

func rigReferences(id string) []string {
	switch id {
	case "char-sol-core":
		return []string{"char-sol-sheet"}
	case "char-sol-arm-tarnished", "char-sol-leg-tarnished":
		return []string{"char-sol-sheet", "char-sol-core"}
	case "char-rook-core", "prop-rook-hook":
		return []string{"char-rook-sheet"}
	case "char-rook-arm", "char-rook-leg-pale", "char-rook-leg-dark":
		return []string{"char-rook-sheet", "char-rook-core"}
	case "char-bailiff-core":
		return []string{"char-bailiff-set"}
	case "char-bailiff-arm", "char-bailiff-leg":
		return []string{"char-bailiff-set", "char-bailiff-core"}
	case "char-ansel-core", "char-ansel-down":
		return []string{"char-ansel-sheet"}
	case "char-ansel-leg":
		return []string{"char-ansel-sheet", "char-ansel-core"}
	case "item-interlock-arm":
		return []string{"item-seal-panel"}
	default:
		return nil
	}
}

func checkCampaignPictures(bindings map[pictureBinding]string) error {
	for _, expected := range []struct {
		level    string
		backdrop string
		floor    string
	}{
		{level: "lantern-quay", backdrop: "bg-quay-back", floor: "terrain-quay"},
		{level: "brass-stairs", backdrop: "bg-stairs-back", floor: "terrain-stairs"},
		{level: "tally-loft", backdrop: "bg-loft-back", floor: "terrain-loft"},
		{level: "pier-nine", backdrop: "bg-pier-back", floor: "terrain-pier"},
		{level: "counting-house-gate", backdrop: "bg-counting-house-gate-back", floor: "terrain-stairs"},
		{level: "suture-annex", backdrop: "bg-annex-ward-back", floor: "terrain-hall"},
		{level: "drowned-pumps", backdrop: "bg-pumps-back", floor: "terrain-pier"},
		{level: "counting-house-hall", backdrop: "bg-hall-back", floor: "terrain-hall"},
		{level: "vault", backdrop: "bg-vault-back", floor: "terrain-hall"},
		{level: "closing-seal", backdrop: "bg-closing-seal-back", floor: "terrain-hall"},
	} {
		floorKey := "ART-WORLD-TERRAIN"
		if expected.floor == "terrain-hall" {
			floorKey = "ART-WORLD-HALL-TERRAIN"
		}
		for _, required := range []struct{ key, id string }{
			{key: "ART-WORLD-BACKDROP", id: expected.backdrop},
			{key: floorKey, id: expected.floor},
			{key: "ART-WORLD-DROPTHROUGH", id: "terrain-dropthrough"},
			{key: "ART-OBJECT-SOL-CORE", id: "char-sol-core"},
			{key: "ART-OBJECT-SOL-ARM", id: "char-sol-arm-tarnished"},
			{key: "ART-OBJECT-SOL-LEG", id: "char-sol-leg-tarnished"},
		} {
			if got := bindings[pictureBinding{place: expected.level, key: required.key}]; got != required.id {
				return fmt.Errorf("%s/%s selects %q, want %q", expected.level, required.key, got, required.id)
			}
		}
	}
	return nil
}

const bindingDialogue = `WORKER: You need a hand?
SOL: Hold the crate. Thanks.
SOL: Is the loan deducted? What's that last line?
CLERK: It came in this morning. Were you the witness?
SOL: I used to work upstairs. Print me the number.
ROOK: Varga? The Concern wants you at a hearing.
SOL: Send me the date.
ROOK: They want you at the clinic first.
SOL: It says hearing. Not examination.
ROOK: Take it up with them.
ROOK: What did you just do?
WREN: That's the fee. Check it.
SOL: You put that number on my receipt.
WREN: Yes. We needed someone who could file.
SOL: You could've asked.
WREN: Would you have come?
ANSEL: I copied the roll. The transfer was under this number. I kept the slip.
SOL: I want it off my account.
ANSEL: Then you want the old gate. The release time was stamped on the wall.
ANSEL: Eleven minutes.
SOL: I can read it.
ANSEL: You were here, then.
SOL: Yes.
ANSEL: The other passage is round the corner.
ANSEL: I'll wait here.
SOL: Go up another step. It's drier.
CLERK: If you sign, I can clear the reference before lunch.
SOL: And the examination?
CLERK: They have a room ready. You'd have to go straight there.
SOL: Who takes him through?
CLERK: He'll need another witness.
ROOK: I need one more collection this quarter. My left leg's already on the notice.
SOL: There's no delivery order. It says hearing.
ROOK: They'll count it if I bring you in. The Concern pays more for you than an ordinary debtor.
ROOK: Go, then. I can't catch you like this.
WREN: You could still settle it.
SOL: I know. Has he got somewhere to sleep?
WREN: Here.
THESSALY: I can send someone down. Has he been out in this weather?
SOL: Since yesterday. I want to see my fitting record.
SOL: You used this on me?
THESSALY: You'd lost all four limbs. The grafts were failing. We had one dose left.
SOL: Who had the others?
THESSALY: The names will be in the transfer annex.
SOL: Did they agree to it?
THESSALY: They were on the ward roll. I can't give you a better answer than that.
OPERATOR: After the second bell. First one's for the pump.
WREN: See the north yard? Four families are still using it. They fence it when the sale goes through.
SOL: On the old clearance?
WREN: Same number. Ilka was on that roll. My niece keeps asking me for the certificate.
SOL: I'll need the original.
WREN: The cooperative has an accession number. Don't lose it.
HALE: Your number is still current. Is the signature yours?
SOL: Yes. Did your office have the occupancy annex?
HALE: We received a clinical-use flag.
SOL: And the clearance said empty.
HALE: You signed it. I can't correct that for you.
SOL: I want the original annex.
HALE: Archive. Give the clerk the accession number.
ROOK: This doesn't authorize transport to your clinic. Who signed the change?
GUARD: Came through the Concern.
ROOK: Send it back. I'm logging it as refused.
CLERK: Requests for the programme's folio are notified to the Concern. Your licence still permits the copy.
CLERK: The clock checks within tolerance. Eleven minutes between those entries. That doesn't tell us whether the lot was empty.
CLERK: There's the received stamp. Hale's initials. The field copy didn't have that annex.
SOL: Can I take a duplicate?
CLERK: Yes. Leave the originals in the tray.
THESSALY: You know what that treatment did for you.
SOL: I know what happened after it.
ANSEL: That's my handwriting. They told me to put the ward number in the consent column. I did.
SOL: I heard people behind the gate. The office said the last transport had left. I signed.
ANSEL: Why didn't you open it?
SOL: They'd already warned me about my licence. I kept waiting for the office. I pulled it eleven minutes later. I could have done it sooner.
ROOK: The witness desk's still open. I can't release this lock from here.
SOL: Keep them back.
CLERK: Both documents under your name?
SOL: Yes.
HALE: Your licence will go for review.
SOL: Where do I sign?
WREN: You want a lift back?
SOL: No. Get him home.`
