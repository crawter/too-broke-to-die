// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestSemanticKeysJSON(t *testing.T) {
	type view struct {
		Objective ObjectiveKey `json:"objective"`
		Rejection RejectionKey `json:"rejection"`
		States    []StateKey   `json:"states"`
	}
	input := view{Objective: ObjectiveDeliverFreight, Rejection: RejectionRegenEvidence, States: []StateKey{StatePending, StateFailed, StateSaved, StateProtected, StateExposed, StateRefuge, StateEvidenceReady}}

	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var restored view
	if err = json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(input, restored) {
		t.Errorf("semantic keys changed: %+v", restored)
	}
	if !strings.Contains(string(data), `"rejection":"TXT-REASON-REGEN-EVIDENCE"`) || !validPresentationID(string(restored.Objective)) {
		t.Errorf("incorrect presentation identity: %s", data)
	}
	for _, state := range restored.States {
		if !validPresentationID(string(state)) {
			t.Errorf("state is not a catalogue identity: %s", state)
		}
	}
	if reflect.TypeFor[ObjectiveKey]() == reflect.TypeFor[RejectionKey]() || reflect.TypeFor[RejectionKey]() == reflect.TypeFor[StateKey]() {
		t.Fatal("semantic key namespaces must be distinct named types")
	}
}

func TestCampaignIdentifierGrammar(t *testing.T) {
	cases := []struct {
		id    string
		valid bool
	}{
		{id: "lantern-quay", valid: true},
		{id: "vault", valid: true},
		{id: "lantern-quay-dock", valid: true},
		{id: "t-freight-quay", valid: true},
		{id: "b-interlock", valid: true},
		{id: "cp-vault-exit", valid: true},
		{id: "o-vault-declaration", valid: true},
		{id: "k17", valid: true},
		{id: "a" + strings.Repeat("b", 159), valid: true},
		{id: "a" + strings.Repeat("b", 160), valid: false},
		{id: "", valid: false},
		{id: "-vault", valid: false},
		{id: "vault-", valid: false},
		{id: "vault--exit", valid: false},
		{id: "vault_exit", valid: false},
		{id: "Vault", valid: false},
		{id: "1-vault", valid: false},
		{id: "vault/exit", valid: false},
		{id: "vault\n", valid: false},
	}
	for _, test := range cases {
		t.Run(test.id, func(t *testing.T) {
			got := ValidCampaignID(test.id)

			if got != test.valid {
				t.Errorf("ValidCampaignID(%q) = %v", test.id, got)
			}
		})
	}
}

func TestIdentifierBoundariesAcceptBothInventories(t *testing.T) {
	cases := []struct {
		pattern *regexp.Regexp
		old     string
		current string
		invalid string
	}{
		{pattern: locationPattern, old: "LOC-HOS", current: "vault", invalid: "LOC-UNKNOWN"},
		{pattern: encounterPattern, old: "ENC-HOS-01", current: "b-rook", invalid: "ENC-HOS-99"},
		{pattern: anchorPattern, old: "ANC-HOS-01", current: "quay-safe", invalid: "ANC-UNKNOWN"},
		{pattern: deedPattern, old: "D-HOS-SUP-01", current: "t-freight-quay", invalid: "freight-quay"},
		{pattern: endingPattern, old: "END-TABLEAU", current: "ending-dispute-registered", invalid: "dispute-registered"},
		{pattern: gatePattern, old: "G-HOS-IN", current: "quay-toll", invalid: "G-UNKNOWN"},
	}
	for _, test := range cases {
		t.Run(test.current, func(t *testing.T) {
			oldOK, currentOK, invalidOK := test.pattern.MatchString(test.old), test.pattern.MatchString(test.current), test.pattern.MatchString(test.invalid)

			if !oldOK || !currentOK || invalidOK {
				t.Errorf("identity boundary old=%v current=%v invalid=%v", oldOK, currentOK, invalidOK)
			}
		})
	}
	for _, prefix := range []string{"OBJ", "CON"} {
		if !validID("quay-terminal", prefix) || !validID(prefix+"-QUAY", prefix) || validID("Quay-terminal", prefix) {
			t.Errorf("invalid mixed-inventory boundary for %s", prefix)
		}
	}
	if validPresentationID("txt-state-pending") || validPresentationID("TXT-state-PENDING") || !validPresentationID("TXT-STATE-PENDING") {
		t.Fatal("presentation identities must remain uppercase catalogue keys")
	}
}
