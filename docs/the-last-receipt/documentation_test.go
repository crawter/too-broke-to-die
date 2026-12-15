// Copyright (C) 2026 crawter
// All rights reserved.

package receipt

import (
	"fmt"
	"os"
	"slices"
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

		for _, required := range []string{
			"The Last Receipt",
			"no generated or inspected images",
			"unexecuted",
		} {
			if !strings.Contains(text, required) {
				t.Errorf("%s lacks delivery boundary %q", file, required)
			}
		}
	}
}

func TestImageInventory(t *testing.T) {
	text := readDocument(t, "asset-schedule.md")

	err := validateInventory(text)
	if err != nil {
		t.Fatal(err)
	}

	for _, required := range []string{
		"first gameplay screen and body rig must be approved",
		"separately model-generated using actual accepted reference images",
		"not sliced mockups or procedural proxies",
		"verified available OpenAI image model",
		"never for runtime packing",
		"Generate Game Assets production and integration remain outstanding",
		"Documents use the runtime receipt-card template",
		"translation, rotation, tint or overlay",
		"SHA-256",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("schedule lacks production contract %q", required)
		}
	}
}

func TestInventoryRejectsIncompleteOrInvalidJobs(t *testing.T) {
	text := readDocument(t, "asset-schedule.md")
	cases := []struct {
		name string
		old  string
		new  string
	}{
		{name: "missing identity", old: "| bg-quay-back | runtime |", new: "| bg-quay-missing | runtime |"},
		{name: "duplicate identity", old: "| terrain-quay | runtime |", new: "| bg-quay-back | runtime |"},
		{name: "reference packed as runtime", old: "| char-sol-sheet | reference-only |", new: "| char-sol-sheet | runtime |"},
		{name: "unknown level", old: "| lantern-quay | none |", new: "| unknown-quay | none |"},
		{name: "forward dependency", old: "| none | none; written direction", new: "| bg-quay-back | none; written direction"},
		{name: "forward reference", old: "| none | none; written direction", new: "| none | bg-quay-back: style"},
		{name: "missing reference", old: "| char-sol-sheet: identity, socket geometry |", new: "| none |"},
		{name: "wrong valid level", old: "| lantern-quay | none |", new: "| vault | none |"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if !strings.Contains(text, test.old) {
				t.Fatal("mutation does not match the schedule")
			}
			mutated := strings.Replace(text, test.old, test.new, 1)

			err := validateInventory(mutated)

			if err == nil {
				t.Fatal("invalid inventory accepted")
			}
		})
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
		"four value bands", "all 16 socket masks", "never mirrored", "1280x720",
		"Master, music and SFX", "one knock, pause, two knocks, dry, identical in L4 and L9",
		"Audio production remains outstanding, with no assigned executor",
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

func validateInventory(text string) error {
	seen := make(map[string]bool)
	bindings := make(map[string][]string)
	counts := make(map[imageClass]int)
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| ID ") || strings.HasPrefix(line, "| ---") {
			continue
		}
		fields := strings.Split(line, "|")
		if len(fields) != 8 {
			return fmt.Errorf("job must have six columns: %s", line)
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		id := fields[1]
		class := imageClass(fields[2])
		expectedClass := runtimeImage
		if slices.Contains(strings.Fields(referenceIDs), id) {
			expectedClass = referenceImage
		} else if !slices.Contains(strings.Fields(runtimeIDs), id) {
			return fmt.Errorf("unknown job %s", id)
		}
		if seen[id] || class != expectedClass {
			return fmt.Errorf("duplicate or misclassified job %s", id)
		}
		if fields[3] == "" || fields[4] == "" || fields[5] == "" || fields[6] == "" {
			return fmt.Errorf("job %s lacks purpose, levels, dependencies or references", id)
		}
		for _, level := range strings.Split(fields[4], ", ") {
			if !slices.Contains(campaignLevels(), level) {
				return fmt.Errorf("job %s has unknown level %s", id, level)
			}
		}
		if fields[5] != "none" {
			for _, dependency := range strings.Split(fields[5], ", ") {
				if !seen[dependency] {
					return fmt.Errorf("job %s depends on non-earlier job %s", id, dependency)
				}
			}
		} else if id != "concept-quay-l1" {
			return fmt.Errorf("job %s lacks its anchor dependency", id)
		}
		if strings.HasPrefix(fields[6], "none;") {
			if id != "concept-quay-l1" {
				return fmt.Errorf("job %s lacks actual reference needs", id)
			}
		} else {
			for _, reference := range strings.Split(fields[6], "; ") {
				name, role, ok := strings.Cut(reference, ": ")
				if !ok || role == "" || !seen[name] {
					return fmt.Errorf("job %s has missing or non-earlier reference %s", id, reference)
				}
			}
		}
		seen[id] = true
		bindings[id] = strings.Split(fields[4], ", ")
		counts[class]++
	}
	if counts[runtimeImage] != 54 || counts[referenceImage] != 5 {
		return fmt.Errorf("got %d runtime and %d reference-only jobs, want 54 and 5", counts[runtimeImage], counts[referenceImage])
	}
	for _, required := range []struct {
		id     string
		levels string
	}{
		{id: "concept-quay-l1", levels: "lantern-quay"},
		{id: "bg-quay-back", levels: "lantern-quay"},
		{id: "terrain-quay", levels: "lantern-quay"},
		{id: "terrain-dropthrough", levels: "lantern-quay"},
		{id: "char-sol-core", levels: strings.Join(campaignLevels(), " ")},
		{id: "char-quay-worker", levels: "lantern-quay"},
		{id: "char-hall-clerk", levels: "lantern-quay counting-house-gate counting-house-hall vault closing-seal"},
		{id: "char-bailiff-core", levels: "lantern-quay brass-stairs"},
		{id: "char-rook-core", levels: "lantern-quay brass-stairs counting-house-gate closing-seal"},
		{id: "bg-stairs-back", levels: "brass-stairs counting-house-gate closing-seal"},
		{id: "terrain-stairs", levels: "brass-stairs counting-house-gate closing-seal"},
		{id: "bg-hall-back", levels: "brass-stairs counting-house-gate counting-house-hall closing-seal"},
		{id: "bg-loft-back", levels: "tally-loft"},
		{id: "terrain-loft", levels: "tally-loft"},
		{id: "bg-pier-back", levels: "pier-nine"},
		{id: "terrain-pier", levels: "pier-nine"},
		{id: "item-gate-pier", levels: "pier-nine"},
		{id: "item-gate-service-pier", levels: "pier-nine counting-house-gate"},
		{id: "clue-lock-plate-insert", levels: "pier-nine"},
		{id: "prop-emergency-release", levels: "pier-nine"},
		{id: "bg-annex-ward-back", levels: "suture-annex"},
		{id: "terrain-hall", levels: "suture-annex counting-house-hall vault"},
		{id: "bg-pumps-back", levels: "drowned-pumps"},
		{id: "bg-vault-back", levels: "vault"},
	} {
		for _, level := range strings.Fields(required.levels) {
			if !slices.Contains(bindings[required.id], level) {
				return fmt.Errorf("job %s lacks required level binding %s", required.id, level)
			}
		}
	}

	return nil
}

const referenceIDs = `concept-quay-l1 char-sol-sheet char-rook-sheet char-bailiff-set char-ansel-sheet`

const runtimeIDs = `bg-quay-back bg-stairs-back bg-loft-back bg-pier-back bg-annex-ward-back bg-pumps-back bg-hall-back bg-vault-back
terrain-quay terrain-stairs terrain-loft terrain-pier terrain-hall terrain-dropthrough
char-sol-core char-sol-arm-tarnished char-sol-leg-tarnished char-rook-core char-rook-arm char-rook-leg-pale char-rook-leg-dark prop-rook-hook
char-bailiff-core char-bailiff-arm char-bailiff-leg char-ansel-core char-ansel-leg char-ansel-down char-wren-sheet char-hale-sheet char-thessaly-sheet char-quay-worker char-hall-clerk
item-console-registry item-terminal-seal item-crate-sealed item-weight-block item-weight-plate item-offering-niche item-switch item-tally-chest item-tally-projectile item-target-marked item-gate-toll item-gate-service-pier item-gate-pier clue-lock-plate-insert prop-emergency-release item-relay item-pickup-medical item-rail-cart prop-counter item-seal-panel item-interlock-arm`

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
