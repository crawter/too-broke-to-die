// Copyright (C) 2026 crawter
// All rights reserved.

package persistence

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"too-broke-to-die/internal/tbtd/campaign"
	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
)

const testCampaignID = "01234567-89ab-4cde-8fab-0123456789ab"

func fixture(t *testing.T) (*Codec, *campaign.Campaign, *content.Campaign) {
	t.Helper()
	codec, owner, manifest, _ := levelSaveFixture(t)
	return codec, owner, manifest
}

func revision(codec *Codec, snapshot campaign.Snapshot) Revision {
	var operation session.OperationID
	var history []session.OperationID
	for sequence := uint64(1); sequence <= snapshot.Data(context.Background()).OperationSequence; sequence++ {
		operation = session.OperationID{Event: fmt.Sprintf("test-operation-%d", sequence), Sequence: sequence}
		history = append(history, operation)
	}
	return Revision{
		CampaignID: testCampaignID, Number: 7, Compatibility: codec.current, Snapshot: snapshot,
		Operation: operation, Operations: history,
		Guidance: Guidance{Tracked: "t-freight-quay", Tutorials: []content.PresentationID{"TUT-REC", "TUT-MOV"}, FirstLaunchNotice: true},
		Metadata: Metadata{LastWriteUTC: time.Date(2026, 11, 12, 10, 20, 30, 0, time.UTC), BuildDescription: "test build"},
	}
}

func encode(t *testing.T, codec *Codec, input Revision) ([]byte, Revision) {
	t.Helper()
	data, result, err := codec.Encode(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	return data, result
}

func candidate(t *testing.T, manifest *content.Campaign, id content.DeedID, attempt uint64) campaign.Certification {
	t.Helper()
	set, err := manifest.LevelData(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, document := range set.Levels {
		for _, task := range document.Tasks {
			if task.ID == id {
				event := levelSaveCertification(t, campaign.Snapshot{}, task)
				event.Attempt = attempt
				return event
			}
		}
	}
	t.Fatalf("missing task %s", id)
	return campaign.Certification{}
}

func prepare(t *testing.T, service *campaign.Campaign, snapshot campaign.Snapshot, transition campaign.Transition) campaign.Snapshot {
	t.Helper()
	transition.CampaignID = testCampaignID
	transition.Sequence = snapshot.Data(t.Context()).OperationSequence + 1
	result, err := service.Prepare(t.Context(), snapshot, transition)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// rewrap recomputes checksums so corruption tests reach semantic validation.
func rewrap(t *testing.T, encoded []byte, change func(*payload)) []byte {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	var value payload
	if err := json.Unmarshal(env.Payload, &value); err != nil {
		t.Fatal(err)
	}
	change(&value)
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	env.Payload, env.PayloadLength, env.PayloadDigest = body, uint64(len(body)), hex.EncodeToString(sum[:])
	result, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func rawEnvelope(t *testing.T, encoded, body []byte) []byte {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	marker := []byte(`"payload":`)
	index := bytes.Index(encoded, marker)
	if index < 0 {
		t.Fatal("missing payload field")
	}
	prefix := string(encoded[:index+len(marker)])
	sum := sha256.Sum256(body)
	prefix = strings.Replace(prefix, fmt.Sprintf(`"payload_length":%d`, env.PayloadLength), fmt.Sprintf(`"payload_length":%d`, len(body)), 1)
	prefix = strings.Replace(prefix, env.PayloadDigest, hex.EncodeToString(sum[:]), 1)
	return append(append([]byte(prefix), body...), '}')
}

func TestExactPayloadAndStrictJSON(t *testing.T) {
	codec, _, _ := fixture(t)
	encoded, _ := encode(t, codec, revision(codec, campaign.Snapshot{}))
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, env.Payload, "", "  "); err != nil {
		t.Fatal(err)
	}

	decoded, err := codec.Decode(t.Context(), rawEnvelope(t, encoded, pretty.Bytes()))
	if err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(pretty.Bytes())
	if decoded.PayloadLength != uint64(pretty.Len()) || decoded.PayloadDigest != hex.EncodeToString(sum[:]) {
		t.Fatal("digest did not use exact whitespace bytes")
	}
	for name, body := range map[string]string{
		"duplicate":  strings.Replace(string(env.Payload), `"anchor":`, `"anchor":"","anchor":`, 1),
		"wrong case": strings.Replace(string(env.Payload), `"receipts":`, `"RECEIPTS":`, 1),
		"unknown":    strings.Replace(string(env.Payload), `"receipts":`, `"health":100,"receipts":`, 1),
		"missing":    strings.Replace(string(env.Payload), `"tracked":"t-freight-quay",`, "", 1),
		"null":       strings.Replace(string(env.Payload), `"first_launch_notice":true`, `"first_launch_notice":null`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := codec.Decode(t.Context(), rawEnvelope(t, encoded, []byte(body)))

			if !errors.Is(err, session.SaveCorrupt) {
				t.Fatalf("accepted invalid JSON: %v", err)
			}
		})
	}
}

func TestMalformedAndCompatibility(t *testing.T) {
	codec, _, _ := fixture(t)
	encoded, _ := encode(t, codec, revision(codec, campaign.Snapshot{}))
	cases := map[string][]byte{
		"empty":            nil,
		"truncated":        encoded[:len(encoded)-1],
		"invalid UTF8":     append(slices.Clone(encoded), 0xff),
		"trailing":         append(slices.Clone(encoded), []byte(` {}`)...),
		"duplicate":        []byte(strings.Replace(string(encoded), `"magic":`, `"magic":"THE-LAST-RECEIPT-SAVE","magic":`, 1)),
		"wrong case":       []byte(strings.Replace(string(encoded), `"magic":`, `"MAGIC":`, 1)),
		"missing revision": []byte(strings.Replace(string(encoded), `"revision":7,`, "", 1)),
		"unknown":          []byte(strings.Replace(string(encoded), `"magic":`, `"extra":0,"magic":`, 1)),
		"length":           []byte(strings.Replace(string(encoded), `"payload_length":`, `"payload_length":1`, 1)),
		"checksum":         []byte(strings.Replace(string(encoded), `test build`, `test buile`, 1)),
		"unicode":          []byte(strings.Replace(string(encoded), `test build`, `\ud800`, 1)),
		"oversize":         make([]byte, MaxRevisionBytes+1),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := codec.Decode(t.Context(), data)

			if !errors.Is(err, session.SaveCorrupt) {
				t.Fatalf("expected corruption: %v", err)
			}
		})
	}
}

func TestEncodeRejectsInvalidInputs(t *testing.T) {
	codec, service, manifest := fixture(t)
	base := revision(codec, campaign.Snapshot{})
	badID, badVersion, badMetadata, badUTF8, badGuidance, badOperation := base, base, base, base, base, base
	badID.CampaignID = "00000000-0000-0000-0000-000000000000"
	badVersion.Compatibility.ManifestDigest = strings.Repeat("b", 64)
	badMetadata.Metadata.LastWriteUTC = time.Time{}
	badUTF8.Metadata.BuildDescription = string([]byte{0xff})
	badGuidance.Guidance.Tutorials = []content.PresentationID{"TUT-REC", "TUT-REC"}
	badOperation.Operation = session.OperationID{Event: "unexpected", Sequence: 1}

	for _, input := range []Revision{badID, badVersion, badMetadata, badUTF8, badGuidance, badOperation} {
		if _, _, err := codec.Encode(t.Context(), input); err == nil {
			t.Fatal("accepted invalid revision input")
		}
	}

	if _, err := NewLevelCodec(t.Context(), nil, manifest, codec.current, nil); err == nil {
		t.Fatal("accepted nil campaign")
	}
	if _, err := NewLevelCodec(t.Context(), service, nil, codec.current, nil); err == nil {
		t.Fatal("accepted nil manifest")
	}
	encoded, _ := encode(t, codec, base)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := codec.Encode(cancelled, base); !errors.Is(err, context.Canceled) {
		t.Fatal("encode cancellation lost")
	}
	if _, err := codec.Decode(cancelled, encoded); !errors.Is(err, context.Canceled) || errors.Is(err, session.SaveCorrupt) {
		t.Fatal("decode cancellation mislabeled as corruption")
	}
}

func TestGuidanceEncodingIsDeterministicAndPrivate(t *testing.T) {
	codec, _, _ := fixture(t)
	first := revision(codec, campaign.Snapshot{})
	second := revision(codec, campaign.Snapshot{})
	slices.Reverse(second.Guidance.Tutorials)
	before := slices.Clone(first.Guidance.Tutorials)

	a, _ := encode(t, codec, first)
	b, _ := encode(t, codec, second)

	if !bytes.Equal(a, b) || !reflect.DeepEqual(before, first.Guidance.Tutorials) {
		t.Fatal("guidance order changed encoding or encoding mutated input")
	}
}

func TestLevelRecoveryStoresCheckpointWithoutPlaybackPosition(t *testing.T) {
	codec, _, _ := fixture(t)
	encoded, _ := encode(t, codec, revision(codec, campaign.Snapshot{}))
	var env envelope
	if err := json.Unmarshal(encoded, &env); err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(env.Payload, &body); err != nil {
		t.Fatal(err)
	}

	decoded, err := codec.Decode(t.Context(), encoded)
	if err != nil {
		t.Fatal(err)
	}

	var checkpoint map[string]json.RawMessage
	if err = json.Unmarshal(body["recovery"], &checkpoint); err != nil {
		t.Fatal(err)
	}
	if decoded.Snapshot.Credits() != 0 || len(checkpoint) != 3 || string(checkpoint["location"]) != `"lantern-quay"` || string(checkpoint["anchor"]) != `"quay-start"` || checkpoint["mode"] == nil {
		t.Fatalf("recovery did not preserve only the level checkpoint: %s", body["recovery"])
	}
	checkpoint["scene_entry"] = json.RawMessage(`"uncommitted-dialogue"`)
	body["recovery"], err = json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(encoded)
	_, err = codec.Decode(t.Context(), rawEnvelope(t, encoded, changed))
	if !errors.Is(err, session.SaveCorrupt) || !bytes.Equal(before, encoded) {
		t.Fatalf("transient playback position was accepted or modified saved bytes: %v", err)
	}
}
