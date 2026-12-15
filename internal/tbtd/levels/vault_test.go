// Copyright (C) 2026 crawter
// All rights reserved.

package levels

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/session"
	"too-broke-to-die/internal/tbtd/settings"
	"too-broke-to-die/internal/tbtd/simulation"
)

type vaultTotals struct {
	receipts     int
	observations int
	checkpoints  int
}

func TestVaultRoute(t *testing.T) {
	ctx := t.Context()
	filesystem := vaultFilesystem(t)
	route := NewHarness(ctx, t, filesystem, NewMemoryStore(ctx))
	route.Start(ctx)

	opening := route.ReadScenes(ctx)

	checkRoute(t, len(opening) == 2 && opening[0].Text == "Requests for the programme's folio are notified to the Concern. Your licence still permits the copy." && opening[0].Speaker == "CHR-CLERK", "folio request did not notify the Concern under Sol's licence")
	vaultTraverse(t, route)
	vaultAccept(t, route)
	measured := vaultTrial(t, route, 90)
	checkRoute(t, route.view.ServiceStatus == "evidence_ready" && measured >= 108 && measured <= 132, "in-tolerance tally impact did not complete the clock trial")
	route.Wait(ctx, 60)
	route.Walk(ctx, 520)
	route.Hold(ctx)
	route.Action(ctx, session.CertifyRequest, "")
	proposal := route.store.Last().Proposal.Data(ctx)
	checkRoute(t, len(proposal.Receipts) == 1 && proposal.Receipts[0].Certification.MeasuredTicks == measured, "proposal did not preserve the measured interval")
	checkRoute(t, slices.Equal(proposal.Receipts[0].Certification.EvidenceObjects, []content.ObjectID{"vault-recorder", "vault-target"}) && proposal.Receipts[0].Certification.Evidence == "timed-act", "clock certification claimed document truth instead of equipment")
	vaultSave(t, route, vaultTotals{}, vaultTotals{receipts: 1})
	vaultResume(t, route)
	receiptScene := route.ReadScenes(ctx)
	wantReceipt := fmt.Sprintf("TIMESTAMP CLOCK TEST. Measured interval: %d ticks. Stamped interval: 120 ticks. Tolerance: +/-12 ticks. Result: PASS. 120 ticks = one second. Archive reader equipment only. Supports the accuracy of the 02:13 and 02:24 timestamps and their eleven-minute interval. Does not certify the truth of the clearance, signature, consent or fire's cause.", measured)
	checkRoute(t, route.view.Progress.Receipts[0].Text == wantReceipt, "ledger omitted measured/stamped intervals, tolerance, result or limits of certification")
	checkRoute(t, len(receiptScene) == 2 && receiptScene[0].Text == wantReceipt && receiptScene[1].Text == "The clock checks within tolerance. Eleven minutes between those entries. That doesn't tell us whether the lot was empty.", "clock receipt card or clerk's qualification differs from the plan")
	vaultCheckGate(t, route.view, "vault-copy-door", content.StateSaved)

	// A committed receipt survives a restart independently of any inspection.
	route = route.Restart(ctx)
	route.ReadScenes(ctx)
	vaultCheckTotals(t, route.view, vaultTotals{receipts: 1})
	checkRoute(t, route.view.Progress.Receipts[0].Text == wantReceipt, "restart changed the measured receipt")
	route.Walk(ctx, 1120)
	route.Action(ctx, session.EnterLevelSection, "vault-compare")
	arrival := route.ReadScenes(ctx)
	checkRoute(t, len(arrival) == 1 && arrival[0].Kind == content.UnitCaption && strings.Contains(arrival[0].Text, "through the ordinary entrance"), "Ansel and Wren did not arrive through the ordinary entrance")
	checkRoute(t, route.Entity(ctx, "vault-wren").X == 100 && route.Entity(ctx, "vault-ansel").X == 240, "outer-counter placements were not preserved")
	checkRoute(t, !slices.Contains(route.view.StateKeys, content.StateFollowing), "a non-Passage arrival enabled following")
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" }), "Thessaly was present before his procedural-notice arrival")
	route.Action(ctx, session.SaveCheckpoint, "vault-compare-start")
	route.Reply(ctx, SaveExactly)
	route.Walk(ctx, 430)
	vaultHoldObject(t, route)
	checkRoute(t, route.view.State == session.StateScene && route.view.Scene.Observation == content.ObservationVaultDocuments && !route.view.Scene.CanSkip, "tray did not open safe, unskippable first inspection")
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" }), "Thessaly arrived before the documents were compared")
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 10 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick && route.view.Scene.Paused, "document inspection advanced simulation time")
	_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SkipLevelScene}}})
	checkRoute(t, errors.Is(err, session.InvalidAction), "uncommitted documents were skippable")
	requestsBeforeInspection := route.store.Requests()
	_, err = route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.RecordObservation, Target: "o-vault-documents"}}})
	checkRoute(t, err != nil && route.store.Requests() == requestsBeforeInspection, "incomplete three-document inspection could be saved")
	documents := vaultReadDocuments(t, route)
	checkRoute(t, len(documents) == 12 && documents[0].Kind == content.UnitDocument, "three-document comparison was not a single runtime inspection card")
	for _, required := range []string{"OCCUPANCY ANNEX", "Received before the clearance", "Hale's initials", "SIGNED EMPTY-SITE CLEARANCE", "02:13", "EMERGENCY INSTRUCTION AND RELEASE LOG", "02:24", "no ignition finding"} {
		checkRoute(t, strings.Contains(documents[0].Text, required), "comparison tray omitted "+required)
	}
	checkRoute(t, slices.Equal(vaultEvidence(documents), []content.EvidenceID{"k15", "k16"}), "document evidence did not preserve campaign order")
	checkRoute(t, documents[3].Text == "There's the received stamp. Hale's initials. The field copy didn't have that annex." && documents[4].Text == "Can I take a duplicate?" && documents[5].Text == "Yes. Leave the originals in the tray.", "copy dialogue differs from the screenplay")
	checkRoute(t, documents[7].Speaker == "CHR-THESSALY" && documents[8].Speaker == "CHR-CLERK" && documents[9].Text == "You know what that treatment did for you." && documents[10].Text == "I know what happened after it.", "Thessaly's request, refusal or limited treatment exchange was lost")
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" }), "Thessaly remained at the counter after his authored departure")
	vaultSave(t, route, vaultTotals{receipts: 1}, vaultTotals{receipts: 1, observations: 1})
	checkRoute(t, route.view.Progress.Observations[0].ID == content.ObservationVaultDocuments && slices.Equal(route.view.Progress.Observations[0].Evidence, []content.EvidenceID{"k15", "k16"}), "document save used a noncanonical identity or payload")

	// The counter checkpoint restores the committed inspection without repeating
	// the archive traversal or Thessaly's arrival.
	route = route.Restart(ctx)
	route.ReadScenes(ctx)
	requests := route.store.Requests()
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" }), "restart restored Thessaly after his committed departure")
	route.Action(ctx, session.RereadObservation, "o-vault-documents")
	checkRoute(t, route.view.Scene.CanSkip && route.view.Scene.Replay, "saved documents cannot be reread or skipped")
	reread := route.ReadScenes(ctx)
	checkRoute(t, slices.Equal(vaultEvidence(reread), []content.EvidenceID{"k15", "k16"}) && route.store.Requests() == requests, "rereading changed durable evidence or wrote a duplicate")
	checkRoute(t, !slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" }), "rereading replayed Thessaly's arrival")
	route.Action(ctx, session.RereadObservation, "o-vault-documents")
	route.Action(ctx, session.SkipLevelScene, "")
	checkRoute(t, route.view.State == session.StateActive && route.store.Requests() == requests, "recorded inspection did not skip without writing")
	route.Walk(ctx, 430)
	vaultHoldObject(t, route)
	checkRoute(t, route.view.State == session.StateActive && route.store.Requests() == requests, "recorded tray interaction replayed or duplicated its observation")
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}})
	route.Walk(ctx, 880)
	route.Action(ctx, session.EnterLevelSection, "vault-declaration")
	admission := route.ReadScenes(ctx)
	checkRoute(t, len(admission) == 6 && admission[0].Kind == content.UnitCaption && admission[0].Perceiver == "CHR-SOL" && admission[0].Evidence == "" && admission[0].Text == "Sol hears a knock. A pause. Then two knocks. Her perception; no source is shown. Ansel does not react.", "knock was not readable, source-free and explicitly Sol's perception")
	checkRoute(t, slices.EqualFunc(admission[1:5], []session.TextView{
		{Text: "That's my handwriting. They told me to put the ward number in the consent column. I did.", Speaker: "CHR-ANSEL"},
		{Text: "I heard people behind the gate. The office said the last transport had left. I signed.", Speaker: "CHR-SOL"},
		{Text: "Why didn't you open it?", Speaker: "CHR-ANSEL"},
		{Text: "They'd already warned me about my licence. I kept waiting for the office. I pulled it eleven minutes later. I could have done it sooner.", Speaker: "CHR-SOL"},
	}, sameSpokenText), "Sol's fixed admission differs from the screenplay")
	vaultCheckGate(t, route.view, "vault-final-door", content.StateWaiting)
	route.Walk(ctx, 450)
	vaultHoldObject(t, route)
	checkRoute(t, route.view.Scene.Observation == content.ObservationVaultDeclaration, "declaration was not attached through an ordinary safe interaction")
	declaration := route.ReadScenes(ctx)
	checkRoute(t, slices.Equal(vaultEvidence(declaration), []content.EvidenceID{"k17"}), "declaration did not present k17 separately from document proof")
	vaultSave(t, route, vaultTotals{receipts: 1, observations: 1}, vaultTotals{receipts: 1, observations: 2})
	checkRoute(t, route.view.Progress.Observations[1].ID == content.ObservationVaultDeclaration && slices.Equal(route.view.Progress.Observations[1].Evidence, []content.EvidenceID{"k17"}), "declaration save used a noncanonical identity or payload")
	vaultCheckGate(t, route.view, "vault-final-door", content.StateSaved)

	// Approach slowly so braking ends inside the desk's interaction range but
	// outside the restoration anchor's smaller point radius.
	route.Walk(ctx, 750)
	route.Settle(ctx)
	vaultUntil(t, route, motion(0.125), func(session.FrameViewData) bool { return route.Entity(ctx, "player").X >= 774 })
	route.Settle(ctx)
	player := route.Entity(ctx, "player")
	checkRoute(t, player.X > 762 && player.X <= 782, "checkpoint approach did not stop within the desk-only interaction range")
	requests = route.store.Requests()
	_, err = route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.SaveCheckpoint, Target: "vault-final"}}})
	checkRoute(t, err != nil && route.store.Requests() == requests, "distant checkpoint was accepted without the desk hold")
	vaultHoldObject(t, route)
	checkRoute(t, route.view.State == session.StateScene && route.view.Scene.ID == "vault-before-final-route", "safe checkpoint was not reachable through a normal interaction")
	route.ReadScenes(ctx)
	vaultSave(t, route, vaultTotals{receipts: 1, observations: 2}, vaultTotals{receipts: 1, observations: 2})
	checkRoute(t, route.view.Progress.Anchor == "vault-final", "acknowledged safe checkpoint was not published before the final route")
	route = route.Restart(ctx)
	route.ReadScenes(ctx)
	checkRoute(t, route.view.Progress.Anchor == "vault-final" && route.Entity(ctx, "player").X == 700, "restart lost the pre-final safe checkpoint")
	requests = route.store.Requests()
	route.Action(ctx, session.SaveCheckpoint, "vault-final")
	checkRoute(t, route.store.Requests() == requests, "repeated checkpoint duplicated a committed save")
	route.Action(ctx, session.RereadObservation, "o-vault-declaration")
	checkRoute(t, route.view.Scene.CanSkip, "committed declaration is not replay-safe")
	route.Action(ctx, session.SkipLevelScene, "")
	route.Action(ctx, session.RecordObservation, "o-vault-declaration")
	checkRoute(t, route.store.Requests() == requests, "committed declaration was recorded twice")
	vaultUntil(t, route, motion(1), func(view session.FrameViewData) bool { return view.Save == session.SavePending })
	exit := route.store.Last().Proposal.Data(ctx)
	checkRoute(t, exit.Level == "closing-seal" && exit.Anchor == "seal-start" && len(exit.Observations) == 2 && len(exit.Checkpoints) == 1, "exit did not propose the next route with both observations and checkpoint")
	vaultSave(t, route, vaultTotals{receipts: 1, observations: 2}, vaultTotals{receipts: 1, observations: 2, checkpoints: 1})
	checkRoute(t, route.view.Progress.Checkpoints[0].ID == content.CheckpointVault && route.view.Progress.Level == content.LevelClosingSeal, "exit did not publish the canonical Vault checkpoint")
	checkRoute(t, slices.Equal(route.store.Snapshot().Data(ctx).Progress, exit.Progress), "exit changed the ordered durable facts")
	var evidence []content.EvidenceID
	for _, observation := range route.view.Progress.Observations {
		evidence = append(evidence, observation.Evidence...)
	}
	checkRoute(t, slices.Equal(evidence, []content.EvidenceID{"k15", "k16", "k17"}), "saved evidence was duplicated or reordered across observations and exit")
	var facts []content.PrerequisiteID
	for _, fact := range exit.Progress {
		facts = append(facts, fact.ID)
	}
	checkRoute(t, slices.Equal(facts, []content.PrerequisiteID{"t-witness-vault", "o-vault-documents", "o-vault-declaration", "cp-vault-exit"}), "clock, documents, declaration and exit were not committed in campaign order")

	// Inspect saved destination without pretending an absent final level exists.
	restarted := NewHarness(ctx, t, filesystem, route.store.Restart())
	restarted.Frame(ctx, session.FrameInput{})
	view := restarted.Reply(ctx, SaveExactly)
	vaultCheckTotals(t, view, vaultTotals{receipts: 1, observations: 2, checkpoints: 1})
	checkRoute(t, view.Progress.Level == content.LevelClosingSeal, "title inspection lost the committed final-route destination")
}

func TestVaultClockFailureResetAndRetry(t *testing.T) {
	for _, test := range []struct {
		name    string
		wait    int
		minimum int
		maximum int
	}{
		{name: "early impact", wait: 0, minimum: 1, maximum: 107},
		{name: "expired clock", wait: 150, minimum: 133, maximum: 240},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			route := NewHarness(ctx, t, vaultFilesystem(t), NewMemoryStore(ctx))
			route.Start(ctx)
			route.ReadScenes(ctx)
			vaultTraverse(t, route)
			vaultAccept(t, route)
			requests := route.store.Requests()

			measured := vaultTrial(t, route, test.wait)

			checkRoute(t, measured >= test.minimum && measured <= test.maximum && route.view.ServiceStatus == string(simulation.ServiceFailed), "out-of-tolerance clock trial was not rejected")
			checkRoute(t, route.store.Requests() == requests && len(route.view.Progress.Receipts) == 0, "out-of-tolerance work was published or submitted for certification")
			route.Wait(ctx, 60)
			route.Walk(ctx, 520)
			route.Hold(ctx)
			_, err := route.TryFrame(ctx, session.FrameInput{Selections: []session.MenuSelection{{Action: session.CertifyRequest}}})
			checkRoute(t, err != nil && route.store.Requests() == requests, "failed clock trial was certifiable")
			route.Action(ctx, "reset_request", "t-witness-vault")
			route.Action(ctx, "confirm", "")
			vaultSave(t, route, vaultTotals{}, vaultTotals{})
			checkRoute(t, route.store.Snapshot().Data(ctx).Attempts[0].Number == 2, "acknowledged reset did not start a fresh attempt")
			vaultResume(t, route)
			measured = vaultTrial(t, route, 90)
			checkRoute(t, route.view.ServiceStatus == "evidence_ready" && measured >= 108 && measured <= 132, "reset clock trial could not be retried successfully")
			route.Wait(ctx, 60)
			route.Walk(ctx, 520)
			route.Hold(ctx)
			route.Action(ctx, session.CertifyRequest, "")
			route.Reply(ctx, SaveExactly)
			checkRoute(t, len(route.view.Progress.Receipts) == 1 && route.store.Snapshot().Data(ctx).Receipts[0].Certification.Attempt == 2, "retry did not produce exactly one receipt for the fresh attempt")
		})
	}
}

func TestVaultMissingLimbRecovery(t *testing.T) {
	ctx := t.Context()
	route := NewHarness(ctx, t, vaultFilesystem(t), NewMemoryStore(ctx))
	route.Start(ctx)
	route.ReadScenes(ctx)
	route.Settle(ctx)

	route.Press(ctx, settings.RemoveLimb)
	route.Wait(ctx, 41)

	checkRoute(t, !route.view.Player.Limbs[0] && route.view.Player.Health == 92, "safe archive removal did not retain the limb mechanics")
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.RemoveLimb, Kind: session.Released}}})
	route.Action(ctx, session.RecoverLimbs, "vault-start")
	route.Press(ctx, settings.Regenerate)
	route.Wait(ctx, 179)
	checkRoute(t, route.view.Player.Limbs == [4]bool{true, true, true, true} && route.store.Snapshot().Credits() == 0, "safe recovery changed campaign credit or failed to restore the missing arm")
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Regenerate, Kind: session.Released}}})
	vaultTraverse(t, route)
	vaultAccept(t, route)
	measured := vaultTrial(t, route, 90)
	checkRoute(t, measured >= 108 && measured <= 132 && route.view.ServiceStatus == "evidence_ready", "recovery left the required clock throw unreachable")
}

func TestVaultDataValidation(t *testing.T) {
	filesystem := vaultFilesystem(t)
	set, err := content.LoadLevels(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}
	text, err := content.LoadEnglish(t.Context(), filesystem)
	if err != nil {
		t.Fatal(err)
	}

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}
	if err = text.ValidateLevelKeys(t.Context(), set); err != nil {
		t.Fatal(err)
	}

	checkRoute(t, len(set.Levels) == 1 && len(set.Levels[0].Level.Sections) == 3 && set.Levels[0].Level.LoadGroup == "level-vault", "Vault is not an independently loadable three-section route")
	checkRoute(t, len(set.Levels[0].Tasks) == 1 && set.Levels[0].Tasks[0].Following == nil, "declaration became a fifth service or enabled following")
	for _, section := range set.Levels[0].Level.Sections {
		checkRoute(t, len(section.Geometry.Hazards) == 0 && len(section.Enemies) == 0, "evidence inspection was placed under hazard or combat timing")
	}
}

func TestVaultRejectsInvalidSceneDeparture(t *testing.T) {
	for _, test := range []struct {
		name       string
		departures []content.ObjectID
	}{
		{name: "unknown actor", departures: []content.ObjectID{"vault-unknown"}},
		{name: "waiting actor", departures: []content.ObjectID{"vault-wren"}},
		{name: "other section", departures: []content.ObjectID{"vault-records-clerk"}},
		{name: "duplicate departure", departures: []content.ObjectID{"vault-thessaly", "vault-thessaly"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			filesystem := vaultFilesystem(t)
			set, err := content.LoadLevels(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			text, err := content.LoadEnglish(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			if err = set.Validate(content.Incremental, text); err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(set.Levels[0].Scenes, func(scene content.LevelScene) bool { return scene.ID == "vault-inspect-documents" })
			checkRoute(t, index >= 0, "missing authored document inspection")
			set.Levels[0].Scenes[index].Departures = test.departures

			err = set.Validate(content.Incremental, text)

			checkRoute(t, err != nil, "invalid scene departure was accepted")
		})
	}
}

func TestVaultCheckpointRequiresSafeInteraction(t *testing.T) {
	for _, test := range []struct {
		name    string
		anchor  content.AnchorID
		trigger content.SceneTrigger
	}{
		{name: "foreign section anchor", anchor: "vault-clock", trigger: content.SceneTrigger{Kind: content.TriggerInteractionCompleted, Section: "vault-declaration", Object: "vault-checkpoint-desk"}},
		{name: "unknown anchor", anchor: "vault-missing", trigger: content.SceneTrigger{Kind: content.TriggerInteractionCompleted, Section: "vault-declaration", Object: "vault-checkpoint-desk"}},
		{name: "no interaction", anchor: "vault-final", trigger: content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: "vault-declaration"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			filesystem := vaultFilesystem(t)
			set, err := content.LoadLevels(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			text, err := content.LoadEnglish(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			if err = set.Validate(content.Incremental, text); err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(set.Levels[0].Scenes, func(scene content.LevelScene) bool { return scene.ID == "vault-before-final-route" })
			checkRoute(t, index >= 0, "missing safe checkpoint interaction")
			set.Levels[0].Scenes[index].Checkpoint = test.anchor
			set.Levels[0].Scenes[index].Trigger = test.trigger

			err = set.Validate(content.Incremental, text)

			checkRoute(t, err != nil, "checkpoint outside a local safe interaction was accepted")
		})
	}
}

func TestVaultRejectsInvalidSceneArrival(t *testing.T) {
	for _, test := range []struct {
		name     string
		arrivals []content.ObjectID
	}{
		{name: "unknown actor", arrivals: []content.ObjectID{"vault-unknown"}},
		{name: "other section", arrivals: []content.ObjectID{"vault-records-clerk"}},
		{name: "nonactor", arrivals: []content.ObjectID{"vault-document-tray"}},
		{name: "duplicate arrival", arrivals: []content.ObjectID{"vault-thessaly", "vault-thessaly"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			filesystem := vaultFilesystem(t)
			set, err := content.LoadLevels(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			text, err := content.LoadEnglish(t.Context(), filesystem)
			if err != nil {
				t.Fatal(err)
			}
			if err = set.Validate(content.Incremental, text); err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(set.Levels[0].Scenes, func(scene content.LevelScene) bool { return scene.ID == "vault-inspect-documents" })
			checkRoute(t, index >= 0, "missing authored document inspection")
			unit := slices.IndexFunc(set.Levels[0].Scenes[index].Units, func(unit content.LevelSceneUnit) bool { return unit.ID == "vault-notified-arrival" })
			checkRoute(t, unit >= 0, "missing procedural-notice arrival")
			set.Levels[0].Scenes[index].Units[unit].Arrivals = test.arrivals

			err = set.Validate(content.Incremental, text)

			checkRoute(t, err != nil, "invalid scene arrival was accepted")
		})
	}
}

func vaultReadDocuments(t *testing.T, route *Harness) []session.TextView {
	t.Helper()

	ctx := t.Context()
	var units []session.TextView
	for index := range 12 {
		present := slices.ContainsFunc(route.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" })
		checkRoute(t, present == (index >= 6), "Thessaly's placement does not match the procedural-notice arrival unit")
		marked := slices.ContainsFunc(route.view.World.Markers, func(marker session.WorldMarker) bool {
			return marker.ID == "vault-thessaly:object"
		})
		checkRoute(t, marked == present, "Thessaly's object marker reveals an absent placement")
		if index == 6 {
			interrupted := route.Restart(ctx)
			interrupted.ReadScenes(ctx)
			checkRoute(t, !slices.ContainsFunc(interrupted.view.Entities, func(entity session.EntityView) bool { return entity.ID == "vault-thessaly" }), "interrupted inspection restored an uncommitted arrival")
		}
		for _, text := range route.view.Texts {
			if text.ID != "" {
				units = append(units, text)
			}
		}
		route.Action(ctx, "scene_advance", "")
	}
	return units
}

func vaultFilesystem(t *testing.T) fstest.MapFS {
	t.Helper()

	root := os.DirFS("../../..")
	names, err := fs.Glob(root, "content/catalogue/en/*.json")
	if err != nil {
		t.Fatal(err)
	}
	names = append(names, "content/catalogue/en/levels/vault.json", "content/data/levels/vault.json")
	filesystem := make(fstest.MapFS, len(names))
	for _, name := range names {
		data, readErr := fs.ReadFile(root, name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		filesystem[name] = &fstest.MapFile{Data: data}
	}
	return filesystem
}

func vaultTraverse(t *testing.T, route *Harness) {
	t.Helper()

	ctx := t.Context()
	vaultUntil(t, route, motion(1), func(session.FrameViewData) bool { return route.Entity(ctx, "vault-block").X >= 340 })
	input := motion(1)
	input.Edges = []session.ActionEdge{{Action: settings.Jump, Kind: session.Pressed}}
	route.Step(ctx, input)
	vaultUntil(t, route, motion(1), func(session.FrameViewData) bool { return route.Entity(ctx, "player").X >= 480 })
	route.Settle(ctx)
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Jump, Kind: session.Released}}})
	route.Walk(ctx, 520)
	checkRoute(t, route.Entity(ctx, "vault-block").X >= 340 && route.Entity(ctx, "player").X > 450, "block and plate did not open a traversable shelf grille")
}

func vaultAccept(t *testing.T, route *Harness) {
	t.Helper()

	ctx := t.Context()
	route.Hold(ctx)
	route.Action(ctx, "accept_request", "t-witness-vault")
	checkRoute(t, route.view.Save == session.SavePending && route.view.Progress.Active == "", "clock acceptance published early")
	route.Reply(ctx, SaveExactly)
	checkRoute(t, route.view.Progress.Active == content.TaskWitnessVault, "clock acceptance was not acknowledged")
	vaultResume(t, route)
}

func vaultTrial(t *testing.T, route *Harness, wait int) int {
	t.Helper()

	ctx := t.Context()
	route.Walk(ctx, 650)
	vaultHoldObject(t, route)
	start := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Interact, Kind: session.Released}}, Values: []session.ActionValue{{Action: settings.Aim, X: 1}}})
	route.Wait(ctx, wait)
	route.Press(ctx, settings.Throw)
	vaultUntil(t, route, motion(0), func(view session.FrameViewData) bool {
		return view.ServiceStatus == "evidence_ready" || view.ServiceStatus == string(simulation.ServiceFailed)
	})
	elapsed := route.view.World.Tick - start
	checkRoute(t, elapsed <= 240, "clock trial exceeded its bounded test window")
	route.Frame(ctx, session.FrameInput{Edges: []session.ActionEdge{{Action: settings.Throw, Kind: session.Released}}})
	return int(elapsed)
}

func vaultHoldObject(t *testing.T, route *Harness) {
	t.Helper()

	ctx := t.Context()
	route.Settle(ctx)
	route.Press(ctx, settings.Interact)
	route.Wait(ctx, 35)
}

func vaultSave(t *testing.T, route *Harness, before, after vaultTotals) {
	t.Helper()

	ctx := t.Context()
	proposal := route.store.Last()
	committed := route.store.Snapshot().Data(ctx)
	anchor := route.view.Progress.Anchor
	checkRoute(t, route.view.Save == session.SavePending, "expected a pending exact-snapshot save")
	vaultCheckTotals(t, route.view, before)
	tick := route.view.World.Tick
	route.Frame(ctx, session.FrameInput{Elapsed: 3 * routeTickInterval})
	checkRoute(t, route.view.World.Tick == tick, "pending save advanced the world")
	route.Reply(ctx, FailSave)
	checkRoute(t, route.view.State == session.StateError, "failed save did not enter recovery")
	checkRoute(t, route.view.Progress.Anchor == anchor, "failed save published the proposed checkpoint")
	vaultCheckTotals(t, route.view, before)
	interrupted := route.Restart(ctx)
	vaultCheckTotals(t, interrupted.view, before)
	checkRoute(t, reflect.DeepEqual(interrupted.store.Snapshot().Data(ctx), committed), "crash installed unacknowledged work")
	route.Retry(ctx)
	checkRoute(t, reflect.DeepEqual(proposal, route.store.Last()), "retry changed the exact proposed snapshot")
	route.Reply(ctx, MismatchSave)
	checkRoute(t, route.view.State == session.StateError && route.view.Error == session.StorageConflict, "mismatched acknowledgment was published")
	checkRoute(t, route.view.Progress.Anchor == anchor, "mismatched save published the proposed checkpoint")
	vaultCheckTotals(t, route.view, before)
	route.Retry(ctx)
	route.Reply(ctx, SaveExactly)
	vaultCheckTotals(t, route.view, after)
	checkRoute(t, route.view.Save == session.SaveConfirmed && reflect.DeepEqual(route.store.Snapshot().Data(ctx), proposal.Proposal.Data(ctx)), "exact acknowledgment did not install the proposed snapshot")
}

func vaultCheckTotals(t *testing.T, view session.FrameViewData, want vaultTotals) {
	t.Helper()

	got := vaultTotals{receipts: len(view.Progress.Receipts), observations: len(view.Progress.Observations), checkpoints: len(view.Progress.Checkpoints)}
	checkRoute(t, got == want, fmt.Sprintf("private or duplicated progress: got %+v, want %+v", got, want))
}

func vaultCheckGate(t *testing.T, view session.FrameViewData, id string, want content.StateKey) {
	t.Helper()

	checkRoute(t, slices.ContainsFunc(view.World.Markers, func(marker session.WorldMarker) bool {
		return marker.ID == id && marker.Kind == "gate" && marker.Key == want
	}), "route gate published unacknowledged proof")
}

func vaultUntil(t *testing.T, route *Harness, input session.FrameInput, done func(session.FrameViewData) bool) {
	t.Helper()

	for range 2400 {
		if done(route.view) {
			return
		}
		route.Step(t.Context(), input)
	}
	t.Fatal("Vault route did not reach its bounded destination")
}

func vaultResume(t *testing.T, route *Harness) {
	t.Helper()

	if route.view.State == session.StatePause {
		route.Action(t.Context(), "resume", "")
	}
}

func vaultEvidence(units []session.TextView) []content.EvidenceID {
	var result []content.EvidenceID
	for _, unit := range units {
		if unit.Evidence != "" {
			result = append(result, unit.Evidence)
		}
	}
	return result
}

func TestVaultAuthoredTimingControlsTheTrial(t *testing.T) {
	ctx := t.Context()
	filesystem := vaultFilesystem(t)
	var document content.LevelDocument
	if err := json.Unmarshal(filesystem["content/data/levels/vault.json"].Data, &document); err != nil {
		t.Fatal(err)
	}
	document.Tasks[0].Timed.StampedTicks = 240
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	filesystem["content/data/levels/vault.json"] = &fstest.MapFile{Data: data}
	route := NewHarness(ctx, t, filesystem, NewMemoryStore(ctx))
	route.Start(ctx)
	route.ReadScenes(ctx)
	vaultTraverse(t, route)
	vaultAccept(t, route)

	vaultTrial(t, route, 90)

	checkRoute(t, route.view.ServiceStatus == string(simulation.ServiceFailed) && len(route.view.Progress.Receipts) == 0, "clock acceptance ignored the tolerance authored in level data")
}
