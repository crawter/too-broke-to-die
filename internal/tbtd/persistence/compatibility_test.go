// Copyright (C) 2026 crawter
// All rights reserved.

package persistence

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/session"
)

// developmentStateSave supplies the campaign fields of the schema-2
// development writer independently of the current campaign and persistence DTOs.
func developmentStateSave(t *testing.T, encoded []byte, fields string) []byte {
	t.Helper()
	var env struct {
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(env.Payload, &body); err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(body["state"], &state); err != nil {
		t.Fatal(err)
	}
	var additions map[string]json.RawMessage
	if err := json.Unmarshal([]byte(fields), &additions); err != nil {
		t.Fatal(err)
	}
	for key, value := range additions {
		state[key] = value
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	body["state"] = data
	data, err = json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return rawEnvelope(t, encoded, data)
}

func TestDevelopmentStateRefusalPreservesFiles(t *testing.T) {
	codec, service, _, _ := levelSaveFixture(t)
	encoded, _ := encode(t, codec, levelSaveRevision(codec, campaign.Snapshot{}, nil))
	encoded = schemaTwoProductSave(t, encoded)
	cases := []struct {
		name   string
		fields string
	}{
		{name: "empty development state", fields: `{"narratives":null,"encounter_events":null,"consequences":null,"emergencies":null,"incidents":null,"debt_cents":0,"critical_items":null,"permit":false,"consent":false,"ending":"","tableau_acknowledged":false}`},
		{name: "narratives", fields: `{"narratives":[]}`},
		{name: "encounter events", fields: `{"encounter_events":[]}`},
		{name: "consequences", fields: `{"consequences":[]}`},
		{name: "emergencies", fields: `{"emergencies":[]}`},
		{name: "incidents", fields: `{"incidents":[]}`},
		{name: "debt", fields: `{"debt_cents":0}`},
		{name: "critical items", fields: `{"critical_items":[]}`},
		{name: "permit", fields: `{"permit":false}`},
		{name: "consent", fields: `{"consent":false}`},
		{name: "ending", fields: `{"ending":""}`},
		{name: "tableau", fields: `{"tableau_acknowledged":false}`},
		{name: "donation", fields: `{"donation_theft":true}`},
		{name: "scene entry", fields: `{"scene_entry":""}`},
		{name: "scene unit", fields: `{"scene_unit":""}`},
	}
	for _, test := range cases {
		for _, layout := range []struct {
			name  string
			mixed bool
		}{
			{name: "both unsupported"},
			{name: "valid sibling", mixed: true},
		} {
			t.Run(test.name+"/"+layout.name, func(t *testing.T) {
				store, files, initial := levelRevisionStore(t, codec)
				unsupported := developmentStateSave(t, encoded, test.fields)
				slots := [2][]byte{unsupported, unsupported}
				if layout.mixed {
					slots[1], _ = encode(t, codec, initial)
				}
				for index, data := range slots {
					temp, err := files.WriteTemp(t.Context(), store.dir, data, MaxRevisionBytes)
					if err != nil {
						t.Fatal(err)
					}
					if _, err = files.ReplaceFile(t.Context(), temp, store.slotName(index)); err != nil {
						t.Fatal(err)
					}
				}
				proposal := levelSaveProposal(t, service, initial.Snapshot, campaign.Transition{Checkpoint: "quay-start"})

				decoded, decodeErr := codec.Decode(t.Context(), unsupported)
				inspection, inspectErr := store.Inspect(t.Context())
				recovered, recoveryErr := store.AcceptRecovery(t.Context(), 0)
				committed, commitErr := store.Commit(t.Context(), 0, initial.PayloadDigest, proposal.operation, proposal.snapshot)
				initialized, initializeErr := store.Initialize(t.Context(), initial)

				var failure *RevisionError
				if !errors.As(decodeErr, &failure) || !errors.Is(decodeErr, session.ContentIncompatible) || failure.Schema != 2 || failure.CampaignID != testCampaignID || decoded.CampaignID != "" {
					t.Fatalf("development save was not clearly refused: %+v, %v", decoded, decodeErr)
				}
				if inspectErr != nil || !errors.Is(inspection.Slots[0].Err, session.ContentIncompatible) || inspection.Slots[0].Revision.CampaignID != "" {
					t.Fatalf("inspection offered unsupported progress: %+v, %v", inspection, inspectErr)
				}
				if !errors.Is(recoveryErr, session.ContentIncompatible) || recovered.CampaignID != "" {
					t.Fatalf("recovery accepted unsupported data: %+v, %v", recovered, recoveryErr)
				}
				if !errors.Is(commitErr, session.ContentIncompatible) || committed.Status != session.StorageIncompatible || committed.Revision.CampaignID != "" {
					t.Fatalf("write accepted unsupported data: %+v, %v", committed, commitErr)
				}
				if !errors.Is(initializeErr, session.StorageConflict) || initialized.Status == session.StorageSucceeded {
					t.Fatalf("initialization replaced unsupported data: %+v, %v", initialized, initializeErr)
				}
				for index, expected := range slots {
					data, err := files.ReadFile(t.Context(), store.slotName(index), MaxRevisionBytes)
					if err != nil || !bytes.Equal(data, expected) {
						t.Fatalf("unsupported save or sibling changed: %v", err)
					}
				}
			})
		}
	}
}
