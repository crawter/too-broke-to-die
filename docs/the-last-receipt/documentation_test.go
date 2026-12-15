// Copyright (C) 2026 crawter
// All rights reserved.

// Package receipt checks the recorded campaign handoff, not generated media.
package receipt

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type imageClassification string

const (
	runtimeImage   imageClassification = "runtime"
	referenceImage imageClassification = "reference-only"
)

type imageAssignment struct {
	id             string
	classification imageClassification
	bindings       string
}

type imageProductionStatus string

const (
	imageNotProduced imageProductionStatus = "not-produced"
	imageAccepted    imageProductionStatus = "accepted"
)

type scheduledImage struct {
	imageAssignment
	purpose      string
	dependencies string
	references   string
	status       imageProductionStatus
}

func TestImageSchedule(t *testing.T) {
	document := readDocument(t, "asset-schedule.md")

	images, err := parseSchedule(document)
	if err != nil {
		t.Fatal(err)
	}

	if err := validateSchedule(images); err != nil {
		t.Fatal(err)
	}
}

func TestImageScheduleRejectsIncompleteHandoff(t *testing.T) {
	document := readDocument(t, "asset-schedule.md")
	images, err := parseSchedule(document)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		mutate func([]scheduledImage) []scheduledImage
	}{
		{name: "missing image", mutate: func(images []scheduledImage) []scheduledImage {
			return images[:len(images)-1]
		}},
		{name: "duplicate identity", mutate: func(images []scheduledImage) []scheduledImage {
			images[1].id = images[0].id
			return images
		}},
		{name: "reference packed as runtime", mutate: func(images []scheduledImage) []scheduledImage {
			images[0].classification = runtimeImage
			return images
		}},
		{name: "incorrect level binding", mutate: func(images []scheduledImage) []scheduledImage {
			images[len(images)-1].bindings = "vault"
			return images
		}},
		{name: "duplicate level binding", mutate: func(images []scheduledImage) []scheduledImage {
			images[0].bindings = "lantern-quay, lantern-quay"
			return images
		}},
		{name: "forward dependency", mutate: func(images []scheduledImage) []scheduledImage {
			images[0].dependencies = "char-sol-sheet"
			return images
		}},
		{name: "unknown dependency", mutate: func(images []scheduledImage) []scheduledImage {
			images[1].dependencies = "unavailable-reference"
			return images
		}},
		{name: "self dependency", mutate: func(images []scheduledImage) []scheduledImage {
			images[1].dependencies = images[1].id
			return images
		}},
		{name: "duplicate dependency", mutate: func(images []scheduledImage) []scheduledImage {
			images[1].dependencies = "concept-quay-l1, concept-quay-l1"
			return images
		}},
		{name: "missing reference needs", mutate: func(images []scheduledImage) []scheduledImage {
			images[1].references = ""
			return images
		}},
		{name: "unfounded production status", mutate: func(images []scheduledImage) []scheduledImage {
			images[1].status = imageAccepted
			return images
		}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			candidate := test.mutate(slices.Clone(images))

			err := validateSchedule(candidate)

			if err == nil {
				t.Fatal("invalid handoff was accepted")
			}
		})
	}
}

func TestCampaignScenesAndDisclosure(t *testing.T) {
	levels := []struct {
		id       string
		sections int
	}{
		{id: "lantern-quay", sections: 3},
		{id: "brass-stairs", sections: 3},
		{id: "tally-loft", sections: 3},
		{id: "pier-nine", sections: 2},
		{id: "counting-house-gate", sections: 3},
		{id: "suture-annex", sections: 2},
		{id: "drowned-pumps", sections: 2},
		{id: "counting-house-hall", sections: 2},
		{id: "vault", sections: 3},
		{id: "closing-seal", sections: 3},
	}
	cases := []struct {
		file   string
		limits []string
	}{
		{
			file: "screenplay.md",
			limits: []string{
				"Sol remembers her decision throughout",
				"The knocks are Sol's subjective perception, never independent evidence.",
				"Regeneration is the only objective extraordinary event.",
				"The cause of regeneration is unknown.",
				"The ignition cause was never established.",
				"The inquiry has no ignition finding.",
				"The clock test supports timestamps and their eleven-minute interval, not the truth of the clearance.",
				"Ansel does not hear or react to them.",
				"The ending is committed and rejects further mutation.",
				"without erasing the original clearance, cancelling debts or establishing liability",
				"no epilogue",
			},
		},
		{
			file: "direction.md",
			limits: []string{
				"Sol remembers her decision throughout.",
				"The knocks are Sol's subjective perception, never independent evidence.",
				"Regeneration is the only objective extraordinary event; its cause is unknown.",
				"The ignition cause was never established, and the inquiry has no ignition finding.",
				"Clock certification supports only timestamps and the eleven-minute interval.",
				"no flashback, gate motion, source image or Ansel reaction confirms it",
				"The historical gate remains shut in every frame, its release housing empty, and the maintenance grille separate.",
				"The committed ending rejects further mutation",
				"does not erase the prior clearance, cancel debts or establish liability",
				"no epilogue",
			},
		},
	}
	headingPattern := regexp.MustCompile(`(?m)^## L[0-9]+ — [a-z-]+$`)

	for _, test := range cases {
		t.Run(test.file, func(t *testing.T) {
			document := readDocument(t, test.file)

			headings := headingPattern.FindAllString(document, -1)

			if len(headings) != len(levels) {
				t.Fatalf("got %d level headings, want ten", len(headings))
			}
			for i, level := range levels {
				want := fmt.Sprintf("## L%d — %s", i+1, level.id)
				if headings[i] != want {
					t.Errorf("level heading %d: got %q, want %q", i+1, headings[i], want)
				}
				start := strings.Index(document, want)
				if start < 0 {
					continue
				}
				section := document[start:]
				if i+1 < len(headings) {
					end := strings.Index(section, headings[i+1])
					if end < 0 {
						t.Fatalf("next level heading %q missing", headings[i+1])
					}
					section = section[:end]
				}
				var scenes []string
				for number := 1; number <= level.sections; number++ {
					scenes = append(scenes, fmt.Sprintf("L%d-S%d", i+1, number))
				}
				checkOrdered(t, section, scenes)
			}
			checkContains(t, document, test.limits)
		})
	}
}

func TestPlayableConsequencesAndEvidence(t *testing.T) {
	screenplay := readDocument(t, "screenplay.md")
	direction := readDocument(t, "direction.md")
	cases := []struct {
		file     string
		document string
		required []string
	}{
		{
			file: "screenplay.md", document: screenplay,
			required: []string{
				"t-freight-quay", "t-deposit-stairs", "t-witness-loft", "t-passage-pier",
				"t-passage-gate", "t-freight-pumps", "t-witness-vault",
				"b-rook", "b-interlock", "t-closing-seal", "ending-dispute-registered",
				"o-vault-documents", "o-vault-declaration",
				"Only one ordinary ticket is active at a time.",
				"Emergency batches are disabled and never insert encounters.",
				"Every accept, reset, abandon, certification, boss victory, level-exit checkpoint, observation and closing certification is a proposed snapshot",
				"acknowledges that exact snapshot",
				"Evidence-ready, pending, failed and mismatched saves are not saved proof.",
				"at regeneration start and completion",
				"regen_evidence_unsaved", "TXT-REASON-REGEN-EVIDENCE",
				"Save the proof before regenerating.",
				"no following state, escort task or pathfinding",
				"The historical gate stays shut.",
				"Only a graft collar closes the receiver contact.",
				"not a Concern commission, limb sale, Wren commission or Rook commission",
				"A failed or out-of-tolerance trial does not certify and remains retryable through reset.",
				"receipt shows measured and stamped intervals, tolerance and result",
				"Regeneration is allowed without held evidence and after saving proof",
				"replay-safe checkpoint before the final route",
				"All seven ordinary receipts and `o-vault-documents` are prerequisites.",
				"Closing terminal requires committed `b-interlock` and `o-vault-declaration`.",
				"no new ticket", "no ticket or second Rook fight",
			},
		},
		{
			file: "direction.md", document: direction,
			required: []string{
				"four value bands", "No filters", "side-view follow camera", "all 16 socket masks",
				"Left sleeve pinned empty, never mirrored", "pale left graft leg, dark right leg",
				"Default-on captions", "1280x720", "reduced flash, shake and motion",
				"Dashed outline / hatched region", "Closed bracket / open bracket", "square with a ring",
				"Save the proof before regenerating.", "Ready, pending, failed and mismatched saves do not release protection.",
				"Stop the assembly at zero health", "separate public terminal intact",
				"no global timer", "no voiceover", "No reverb implying an entity",
				"amb-quay", "amb-interior", "amb-pumps", "music-bed", "sfx-step", "sfx-motion",
				"sfx-limb", "sfx-hit", "sfx-throw", "sfx-gate", "sfx-service", "sfx-knock",
				"Mixer groups: master, music and SFX.",
			},
		},
	}

	for _, test := range cases {
		t.Run(test.file, func(t *testing.T) {
			checkContains(t, test.document, test.required)
		})
	}

	var evidence []string
	for number := 1; number <= 17; number++ {
		evidence = append(evidence, fmt.Sprintf("| K%d |", number))
	}
	checkOrdered(t, screenplay, evidence)
	checkOrdered(t, direction, []string{
		"1. Backdrop.", "2. Terrain.", "3. Static props.", "4. Interactive props.",
		"5. Characters.", "6. Loose limbs and projectiles.", "7. Effects and warnings.", "8. Runtime UI.",
	})
}

func TestVerbatimEnglishScreenplay(t *testing.T) {
	document := readDocument(t, "screenplay.md")
	// Independent transcript from the supplied binding screenplay, in play order.
	transcript := `WORKER: You need a hand?
SOL: Hold the crate. Thanks.
FREIGHT DELIVERED. Fee approved. Loan deduction recorded. Witness: Varga. Cross-reference: Pier Nine clearance.
SOL: Is the loan deducted? What's that last line?
CLERK: It came in this morning. Were you the witness?
SOL: I used to work upstairs. Print me the number.
ROOK: Varga? The Concern wants you at a hearing.
SOL: Send me the date.
ROOK: They want you at the clinic first.
SOL: It says hearing. Not examination.
ROOK: Take it up with them.
BRASS STAIRS HOIST OFFICE — Stair-lift continuity test. Seat a graft collar in the receiving cradle to close the contact, then operate the switch. Rail cart release follows the test. Fee paid by the hoist office on the certified receipt.
ROOK: What did you just do?
WREN: That's the fee. Check it.
SOL: You put that number on my receipt.
WREN: Yes. We needed someone who could file.
SOL: You could've asked.
WREN: Would you have come?
ANSEL: I copied the roll. The transfer was under this number. I kept the slip.
SOL: I want it off my account.
ANSEL: Then you want the old gate. The release time was stamped on the wall.
CLEARANCE FILED 02:13 — VARGA
EMERGENCY OPEN 02:24 — VARGA.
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
PASSAGE CERTIFIED. Filing witness: Sol Varga. Pier Nine reference retained.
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
DISPUTE REGISTERED. Pier Nine transfer stayed pending inquiry. Prior clearance retained. Filing witness: Sol Varga. Licence review referred. Duplicate issued to the cooperative.
WREN: You want a lift back?
SOL: No. Get him home.`

	var lines []string
	for _, line := range strings.Split(transcript, "\n") {
		lines = append(lines, "> "+line+"\n")
	}

	checkOrdered(t, document, lines)
}

func TestProductionBoundaryIsExplicit(t *testing.T) {
	cases := []struct {
		file     string
		required []string
	}{
		{
			file: "screenplay.md",
			required: []string{
				"This documentation delivers no generated or inspected images.",
				"PR #50 was selected in the chat; the user accepted the brief",
				"The PDD could not be read", "superseded discovery context",
				"Separate Screenwriter and Visual Director roles did not run.",
				"Image generation, pixel inspection and independent literary or directorial review remain unexecuted.",
			},
		},
		{
			file: "direction.md",
			required: []string{
				"This documentation delivers no generated or inspected images.",
				"Separate Screenwriter and Visual Director roles did not run.",
				"not a directly read PDD", "Proxy artwork is not accepted final media.",
				"pixel inspection, independent literary or directorial review",
			},
		},
		{
			file: "asset-schedule.md",
			required: []string{
				"This documentation delivers no generated or inspected images.",
				"Generate Game Assets", "production and subsequent integration remain outstanding follow-up work",
				"not completed or cancelled by proxies", "runs on a base without this direction",
				"has no input carrying it", "no evidenced handoff of returned files to a writer",
				"An authorized OpenAI credential is not established.",
				"base containing these documents", "authorized model access", "accepted reference images where required",
				"evidenced transfer of images, receipts and rights evidence to a code-writing run",
				"Reference-only images are never packed or loaded at runtime.",
				"No proxy is accepted final media.", "no image exists", "pixel inspection",
				"SHA-256", "inspected_by", "licence or permission", "rights evidence",
				"one runtime receipt-card template", "translation, rotation, tint or overlay",
				"release mode rejects proxies", "independent literary or directorial review remain unexecuted",
			},
		},
	}

	for _, test := range cases {
		t.Run(test.file, func(t *testing.T) {
			document := readDocument(t, test.file)

			checkContains(t, document, test.required)
		})
	}
}

func readDocument(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		t.Fatalf("%s is empty", name)
	}

	return string(data)
}

func checkContains(t *testing.T, document string, required []string) {
	t.Helper()

	for _, fragment := range required {
		if !strings.Contains(strings.ToLower(document), strings.ToLower(fragment)) {
			t.Errorf("missing handoff constraint: %q", fragment)
		}
	}
}

func checkOrdered(t *testing.T, document string, required []string) {
	t.Helper()

	position := 0
	for _, fragment := range required {
		index := strings.Index(document[position:], fragment)
		if index < 0 {
			t.Errorf("missing or out of order: %q", fragment)
			return
		}
		position += index + len(fragment)
	}
}

func parseSchedule(document string) ([]scheduledImage, error) {
	var images []scheduledImage
	for _, line := range strings.Split(document, "\n") {
		if !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "| ID |") || strings.HasPrefix(line, "| --- |") {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) != 9 || parts[0] != "" || parts[len(parts)-1] != "" {
			return nil, fmt.Errorf("image row needs seven cells: %q", line)
		}
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		images = append(images, scheduledImage{
			imageAssignment: imageAssignment{id: parts[1], classification: imageClassification(parts[2]), bindings: parts[4]},
			purpose:         parts[3],
			dependencies:    parts[5],
			references:      parts[6],
			status:          imageProductionStatus(parts[7]),
		})
	}

	return images, nil
}

func validateSchedule(images []scheduledImage) error {
	expected := expectedImageAssignments()
	if len(images) != len(expected) {
		return fmt.Errorf("got %d image jobs, want 54 runtime and five reference-only", len(images))
	}

	assignments := make(map[string]imageAssignment, len(expected))
	for _, image := range expected {
		assignments[image.id] = image
	}
	seen := make(map[string]bool, len(images))
	var runtimeCount, referenceCount int
	for _, image := range images {
		assignment, ok := assignments[image.id]
		if !ok || seen[image.id] {
			return fmt.Errorf("unknown or duplicate image %q", image.id)
		}
		if image.classification != assignment.classification {
			return fmt.Errorf("%s has incorrect classification %q", image.id, image.classification)
		}
		if image.purpose == "" || image.references == "" || image.status != imageNotProduced {
			return fmt.Errorf("%s needs a purpose, reference needs and honest not-produced status", image.id)
		}
		bindings, err := uniqueList(image.bindings)
		if err != nil {
			return fmt.Errorf("%s bindings: %w", image.id, err)
		}
		wantBindings, err := uniqueList(assignment.bindings)
		if err != nil {
			return err
		}
		slices.Sort(bindings)
		slices.Sort(wantBindings)
		if !slices.Equal(bindings, wantBindings) {
			return fmt.Errorf("%s bindings: got %v, want %v", image.id, bindings, wantBindings)
		}
		if image.dependencies == "none" {
			if image.id != "concept-quay-l1" {
				return fmt.Errorf("%s needs earlier accepted visual references", image.id)
			}
		} else {
			dependencies, err := uniqueList(image.dependencies)
			if err != nil {
				return fmt.Errorf("%s dependencies: %w", image.id, err)
			}
			for _, dependency := range dependencies {
				if !seen[dependency] {
					return fmt.Errorf("%s dependency %s must name an earlier image", image.id, dependency)
				}
			}
		}
		seen[image.id] = true
		switch image.classification {
		case runtimeImage:
			runtimeCount++
		case referenceImage:
			referenceCount++
		default:
			return fmt.Errorf("%s has unrecognized classification", image.id)
		}
	}
	if runtimeCount != 54 || referenceCount != 5 {
		return fmt.Errorf("got %d runtime and %d reference-only images", runtimeCount, referenceCount)
	}

	return nil
}

func uniqueList(value string) ([]string, error) {
	items := strings.Split(value, ",")
	seen := make(map[string]bool, len(items))
	for i := range items {
		items[i] = strings.TrimSpace(items[i])
		if items[i] == "" || seen[items[i]] {
			return nil, fmt.Errorf("empty or duplicate list member in %q", value)
		}
		seen[items[i]] = true
	}

	return items, nil
}

// This inventory is independent of the Markdown parser and of runtime manifests.
func expectedImageAssignments() []imageAssignment {
	return []imageAssignment{
		{id: "concept-quay-l1", classification: referenceImage, bindings: "lantern-quay"},
		{id: "char-sol-sheet", classification: referenceImage, bindings: "lantern-quay, brass-stairs, tally-loft, pier-nine, counting-house-gate, suture-annex, drowned-pumps, counting-house-hall, vault, closing-seal"},
		{id: "char-rook-sheet", classification: referenceImage, bindings: "lantern-quay, brass-stairs, counting-house-gate, counting-house-hall, closing-seal"},
		{id: "char-bailiff-set", classification: referenceImage, bindings: "lantern-quay, brass-stairs, tally-loft, counting-house-gate, counting-house-hall"},
		{id: "char-ansel-sheet", classification: referenceImage, bindings: "tally-loft, pier-nine, counting-house-gate, suture-annex, drowned-pumps, vault, closing-seal"},
		{id: "bg-quay-back", classification: runtimeImage, bindings: "lantern-quay"},
		{id: "bg-stairs-back", classification: runtimeImage, bindings: "brass-stairs, counting-house-gate, closing-seal"},
		{id: "bg-loft-back", classification: runtimeImage, bindings: "tally-loft"},
		{id: "bg-pier-back", classification: runtimeImage, bindings: "pier-nine"},
		{id: "bg-annex-ward-back", classification: runtimeImage, bindings: "suture-annex"},
		{id: "bg-pumps-back", classification: runtimeImage, bindings: "drowned-pumps"},
		{id: "bg-hall-back", classification: runtimeImage, bindings: "brass-stairs, counting-house-gate, counting-house-hall, closing-seal"},
		{id: "bg-vault-back", classification: runtimeImage, bindings: "vault"},
		{id: "terrain-quay", classification: runtimeImage, bindings: "lantern-quay"},
		{id: "terrain-stairs", classification: runtimeImage, bindings: "brass-stairs, counting-house-gate, closing-seal"},
		{id: "terrain-loft", classification: runtimeImage, bindings: "tally-loft"},
		{id: "terrain-pier", classification: runtimeImage, bindings: "pier-nine, drowned-pumps"},
		{id: "terrain-hall", classification: runtimeImage, bindings: "brass-stairs, counting-house-gate, suture-annex, counting-house-hall, vault, closing-seal"},
		{id: "terrain-dropthrough", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, pier-nine, suture-annex, drowned-pumps, vault"},
		{id: "char-sol-core", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, pier-nine, counting-house-gate, suture-annex, drowned-pumps, counting-house-hall, vault, closing-seal"},
		{id: "char-sol-arm-tarnished", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, pier-nine, counting-house-gate, suture-annex, drowned-pumps, counting-house-hall, vault, closing-seal"},
		{id: "char-sol-leg-tarnished", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, pier-nine, counting-house-gate, suture-annex, drowned-pumps, counting-house-hall, vault, closing-seal"},
		{id: "char-rook-core", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, counting-house-gate, counting-house-hall, closing-seal"},
		{id: "char-rook-arm", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, counting-house-gate, counting-house-hall, closing-seal"},
		{id: "char-rook-leg-pale", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, counting-house-gate, counting-house-hall, closing-seal"},
		{id: "char-rook-leg-dark", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, counting-house-gate, counting-house-hall, closing-seal"},
		{id: "prop-rook-hook", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, counting-house-gate, counting-house-hall, closing-seal"},
		{id: "char-bailiff-core", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, counting-house-gate, counting-house-hall"},
		{id: "char-bailiff-arm", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, counting-house-gate, counting-house-hall"},
		{id: "char-bailiff-leg", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, counting-house-gate, counting-house-hall"},
		{id: "char-ansel-core", classification: runtimeImage, bindings: "tally-loft, pier-nine, counting-house-gate, suture-annex, drowned-pumps, vault, closing-seal"},
		{id: "char-ansel-leg", classification: runtimeImage, bindings: "tally-loft, pier-nine, counting-house-gate, suture-annex, drowned-pumps, vault, closing-seal"},
		{id: "char-ansel-down", classification: runtimeImage, bindings: "pier-nine, counting-house-gate"},
		{id: "char-wren-sheet", classification: runtimeImage, bindings: "tally-loft, counting-house-gate, drowned-pumps, vault, closing-seal"},
		{id: "char-hale-sheet", classification: runtimeImage, bindings: "counting-house-hall, closing-seal"},
		{id: "char-thessaly-sheet", classification: runtimeImage, bindings: "suture-annex, vault"},
		{id: "char-quay-worker", classification: runtimeImage, bindings: "lantern-quay, drowned-pumps"},
		{id: "char-hall-clerk", classification: runtimeImage, bindings: "lantern-quay, counting-house-gate, counting-house-hall, vault, closing-seal"},
		{id: "item-console-registry", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, pier-nine, counting-house-gate, drowned-pumps, vault"},
		{id: "item-terminal-seal", classification: runtimeImage, bindings: "closing-seal"},
		{id: "item-crate-sealed", classification: runtimeImage, bindings: "lantern-quay"},
		{id: "item-weight-block", classification: runtimeImage, bindings: "tally-loft, counting-house-gate, suture-annex, drowned-pumps, vault"},
		{id: "item-weight-plate", classification: runtimeImage, bindings: "tally-loft, pier-nine, counting-house-gate, suture-annex, vault"},
		{id: "item-offering-niche", classification: runtimeImage, bindings: "brass-stairs"},
		{id: "item-switch", classification: runtimeImage, bindings: "brass-stairs, tally-loft, pier-nine, counting-house-gate, suture-annex, vault"},
		{id: "item-tally-chest", classification: runtimeImage, bindings: "tally-loft, counting-house-gate, vault, closing-seal"},
		{id: "item-tally-projectile", classification: runtimeImage, bindings: "tally-loft, counting-house-gate, vault, closing-seal"},
		{id: "item-target-marked", classification: runtimeImage, bindings: "tally-loft, counting-house-gate, vault, closing-seal"},
		{id: "item-gate-toll", classification: runtimeImage, bindings: "lantern-quay"},
		{id: "item-gate-service-pier", classification: runtimeImage, bindings: "pier-nine, counting-house-gate"},
		{id: "item-gate-pier", classification: runtimeImage, bindings: "pier-nine"},
		{id: "clue-lock-plate-insert", classification: runtimeImage, bindings: "pier-nine"},
		{id: "prop-emergency-release", classification: runtimeImage, bindings: "pier-nine"},
		{id: "item-relay", classification: runtimeImage, bindings: "counting-house-gate, closing-seal"},
		{id: "item-pickup-medical", classification: runtimeImage, bindings: "counting-house-gate, suture-annex, closing-seal"},
		{id: "item-rail-cart", classification: runtimeImage, bindings: "brass-stairs"},
		{id: "prop-counter", classification: runtimeImage, bindings: "lantern-quay, brass-stairs, tally-loft, counting-house-gate, suture-annex, counting-house-hall, vault, closing-seal"},
		{id: "item-seal-panel", classification: runtimeImage, bindings: "counting-house-gate, closing-seal"},
		{id: "item-interlock-arm", classification: runtimeImage, bindings: "closing-seal"},
	}
}
