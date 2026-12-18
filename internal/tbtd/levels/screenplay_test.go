// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"slices"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

// verifyCampaignScreenplay checks the supplied screenplay against what the
// player actually read, not against a second traversal of the catalogue. Extra
// practical instructions may occur between these ordered, verbatim exchanges.
func verifyCampaignScreenplay(t *testing.T, route *Harness) {
	t.Helper()
	want := []session.TextView{
		{Speaker: "CHR-WORKER", Text: "You need a hand?"},
		{Speaker: "CHR-SOL", Text: "Hold the crate. Thanks."},
		{Speaker: "CHR-SOL", Text: "Is the loan deducted? What's that last line?"},
		{Speaker: "CHR-CLERK", Text: "It came in this morning. Were you the witness?"},
		{Speaker: "CHR-SOL", Text: "I used to work upstairs. Print me the number."},
		{Speaker: "CHR-ROOK", Text: "Varga? The Concern wants you at a hearing."},
		{Speaker: "CHR-SOL", Text: "Send me the date."},
		{Speaker: "CHR-ROOK", Text: "They want you at the clinic first."},
		{Speaker: "CHR-SOL", Text: "It says hearing. Not examination."},
		{Speaker: "CHR-ROOK", Text: "Take it up with them."},
		{Speaker: "CHR-ROOK", Text: "What did you just do?"},
		{Speaker: "CHR-WREN", Text: "That's the fee. Check it."},
		{Speaker: "CHR-SOL", Text: "You put that number on my receipt."},
		{Speaker: "CHR-WREN", Text: "Yes. We needed someone who could file."},
		{Speaker: "CHR-SOL", Text: "You could've asked."},
		{Speaker: "CHR-WREN", Text: "Would you have come?"},
		{Speaker: "CHR-ANSEL", Text: "I copied the roll. The transfer was under this number. I kept the slip."},
		{Speaker: "CHR-SOL", Text: "I want it off my account."},
		{Speaker: "CHR-ANSEL", Text: "Then you want the old gate. The release time was stamped on the wall."},
		{Speaker: "CHR-ANSEL", Text: "Eleven minutes."},
		{Speaker: "CHR-SOL", Text: "I can read it."},
		{Speaker: "CHR-ANSEL", Text: "You were here, then."},
		{Speaker: "CHR-SOL", Text: "Yes."},
		{Speaker: "CHR-ANSEL", Text: "The other passage is round the corner."},
		{Speaker: "CHR-ANSEL", Text: "I'll wait here."},
		{Speaker: "CHR-SOL", Text: "Go up another step. It's drier."},
		{Speaker: "CHR-CLERK", Text: "If you sign, I can clear the reference before lunch."},
		{Speaker: "CHR-SOL", Text: "And the examination?"},
		{Speaker: "CHR-CLERK", Text: "They have a room ready. You'd have to go straight there."},
		{Speaker: "CHR-SOL", Text: "Who takes him through?"},
		{Speaker: "CHR-CLERK", Text: "He'll need another witness."},
		{Speaker: "CHR-ROOK", Text: "I need one more collection this quarter. My left leg's already on the notice."},
		{Speaker: "CHR-SOL", Text: "There's no delivery order. It says hearing."},
		{Speaker: "CHR-ROOK", Text: "They'll count it if I bring you in. The Concern pays more for you than an ordinary debtor."},
		{Speaker: "CHR-ROOK", Text: "Go, then. I can't catch you like this."},
		{Speaker: "CHR-WREN", Text: "You could still settle it."},
		{Speaker: "CHR-SOL", Text: "I know. Has he got somewhere to sleep?"},
		{Speaker: "CHR-WREN", Text: "Here."},
		{Speaker: "CHR-THESSALY", Text: "I can send someone down. Has he been out in this weather?"},
		{Speaker: "CHR-SOL", Text: "Since yesterday. I want to see my fitting record."},
		{Speaker: "CHR-SOL", Text: "You used this on me?"},
		{Speaker: "CHR-THESSALY", Text: "You'd lost all four limbs. The grafts were failing. We had one dose left."},
		{Speaker: "CHR-SOL", Text: "Who had the others?"},
		{Speaker: "CHR-THESSALY", Text: "The names will be in the transfer annex."},
		{Speaker: "CHR-SOL", Text: "Did they agree to it?"},
		{Speaker: "CHR-THESSALY", Text: "They were on the ward roll. I can't give you a better answer than that."},
		{Speaker: "CHR-OPERATOR", Text: "After the second bell. First one's for the pump."},
		{Speaker: "CHR-WREN", Text: "See the north yard? Four families are still using it. They fence it when the sale goes through."},
		{Speaker: "CHR-SOL", Text: "On the old clearance?"},
		{Speaker: "CHR-WREN", Text: "Same number. Ilka was on that roll. My niece keeps asking me for the certificate."},
		{Speaker: "CHR-SOL", Text: "I'll need the original."},
		{Speaker: "CHR-WREN", Text: "The cooperative has an accession number. Don't lose it."},
		{Speaker: "CHR-HALE", Text: "Your number is still current. Is the signature yours?"},
		{Speaker: "CHR-SOL", Text: "Yes. Did your office have the occupancy annex?"},
		{Speaker: "CHR-HALE", Text: "We received a clinical-use flag."},
		{Speaker: "CHR-SOL", Text: "And the clearance said empty."},
		{Speaker: "CHR-HALE", Text: "You signed it. I can't correct that for you."},
		{Speaker: "CHR-SOL", Text: "I want the original annex."},
		{Speaker: "CHR-HALE", Text: "Archive. Give the clerk the accession number."},
		{Speaker: "CHR-ROOK", Text: "This doesn't authorize transport to your clinic. Who signed the change?"},
		{Speaker: "CHR-GUARD", Text: "Came through the Concern."},
		{Speaker: "CHR-ROOK", Text: "Send it back. I'm logging it as refused."},
		{Speaker: "CHR-CLERK", Text: "Requests for the programme's folio are notified to the Concern. Your licence still permits the copy."},
		{Speaker: "CHR-CLERK", Text: "The clock checks within tolerance. Eleven minutes between those entries. That doesn't tell us whether the lot was empty."},
		{Speaker: "CHR-CLERK", Text: "There's the received stamp. Hale's initials. The field copy didn't have that annex."},
		{Speaker: "CHR-SOL", Text: "Can I take a duplicate?"},
		{Speaker: "CHR-CLERK", Text: "Yes. Leave the originals in the tray."},
		{Speaker: "CHR-THESSALY", Text: "You know what that treatment did for you."},
		{Speaker: "CHR-SOL", Text: "I know what happened after it."},
		{Speaker: "CHR-ANSEL", Text: "That's my handwriting. They told me to put the ward number in the consent column. I did."},
		{Speaker: "CHR-SOL", Text: "I heard people behind the gate. The office said the last transport had left. I signed."},
		{Speaker: "CHR-ANSEL", Text: "Why didn't you open it?"},
		{Speaker: "CHR-SOL", Text: "They'd already warned me about my licence. I kept waiting for the office. I pulled it eleven minutes later. I could have done it sooner."},
		{Speaker: "CHR-ROOK", Text: "The witness desk's still open. I can't release this lock from here."},
		{Speaker: "CHR-SOL", Text: "Keep them back."},
		{Speaker: "CHR-CLERK", Text: "Both documents under your name?"},
		{Speaker: "CHR-SOL", Text: "Yes."},
		{Speaker: "CHR-HALE", Text: "Your licence will go for review."},
		{Speaker: "CHR-SOL", Text: "Where do I sign?"},
		{Speaker: "CHR-WREN", Text: "You want a lift back?"},
		{Speaker: "CHR-SOL", Text: "No. Get him home."},
	}
	position := 0
	seen := make(map[content.PresentationID]bool)
	seenEvidence := make(map[content.EvidenceID]bool)
	var evidence []content.EvidenceID
	for _, unit := range route.transcript {
		// A work-order document may share its catalogue entry with a later
		// evidence unit. Evidence identity is independent of that text key.
		if unit.Kind == content.UnitEvidence && !seenEvidence[unit.Evidence] {
			evidence = append(evidence, unit.Evidence)
			seenEvidence[unit.Evidence] = true
		}
		if seen[unit.ID] {
			continue // Explicit rereading must not count as first presentation.
		}
		seen[unit.ID] = true
		checkRoute(t, unit.Text != "", "scene requires sound instead of readable English")
		if position < len(want) && unit.Kind == content.UnitDialogue && sameSpokenText(unit, want[position]) {
			position++
		}
	}

	if position != len(want) {
		t.Fatalf("screenplay stopped before %s: %s", want[position].Speaker, want[position].Text)
	}
	checkRoute(t, slices.Equal(evidence, []content.EvidenceID{"k01", "k02", "k03", "k04", "k05", "k06", "k07", "k08", "k09", "k10", "k11", "k12", "k13", "k14", "k15", "k16", "k17"}), "first evidence presentation did not follow the supplied order")
}
