// Copyright (C) 2026 crawter
// All rights reserved.

package content_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	"too-broke-to-die/internal/tbtd/content"
	"too-broke-to-die/internal/tbtd/contenttest"
)

func TestLevelValidationModes(t *testing.T) {
	partial, text := levelFixtures(t)
	complete, err := contenttest.Complete(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		set  *content.LevelSet
		mode content.Mode
		pass bool
	}{
		{name: "incremental installation", set: partial, mode: content.Incremental, pass: true},
		{name: "incomplete installation", set: partial, mode: content.Complete},
		{name: "complete synthetic campaign", set: complete, mode: content.Complete, pass: true},
		{name: "complete in incremental mode", set: complete, mode: content.Incremental, pass: true},
		{name: "reserved mode", set: complete, mode: content.Mode(1)},
		{name: "unknown mode", set: complete, mode: content.Mode(99)},
		{name: "nil set", mode: content.Incremental},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := test.set.Validate(test.mode, text)

			if (err == nil) != test.pass {
				t.Fatalf("pass=%v, got %v", test.pass, err)
			}
		})
	}
}

func TestLevelValidationTextBoundary(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(contenttest.TextResolver) content.TextResolver
		pass    bool
		missing bool
	}{
		{name: "nil interface", prepare: func(contenttest.TextResolver) content.TextResolver { return nil }},
		{name: "typed nil", prepare: func(contenttest.TextResolver) content.TextResolver { return contenttest.TextResolver(nil) }},
		{
			name: "missing goal",
			prepare: func(text contenttest.TextResolver) content.TextResolver {
				delete(text, "TXT-FIXTURE-GOAL")
				return text
			},
			missing: true,
		},
		{
			name: "missing scene text",
			prepare: func(text contenttest.TextResolver) content.TextResolver {
				delete(text, "TXT-LANTERN-QUAY-EVIDENCE")
				return text
			},
			missing: true,
		},
		{
			name: "wording is not validated",
			prepare: func(text contenttest.TextResolver) content.TextResolver {
				text["TXT-FIXTURE-GOAL"] = content.TextEntry{}
				return text
			},
			pass: true,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, text := levelFixtures(t)
			resolver := test.prepare(text)

			err := set.Validate(content.Incremental, resolver)

			if (err == nil) != test.pass || errors.Is(err, content.ErrMissingReference) != test.missing {
				t.Fatalf("pass=%v missing=%v: %v", test.pass, test.missing, err)
			}
		})
	}
}

func TestLevelValidationRegisteredAbsentReferences(t *testing.T) {
	cases := []struct {
		name string
		refs []content.Prerequisite
		pass bool
	}{
		{name: "absent canonical owners", refs: []content.Prerequisite{{Kind: content.PrerequisiteReceipt, ID: "t-freight-pumps"}, {Kind: content.PrerequisiteObservation, ID: "o-vault-documents"}, {Kind: content.PrerequisiteCheckpoint, ID: "cp-vault-exit"}}, pass: true},
		{name: "unregistered receipt", refs: []content.Prerequisite{{Kind: content.PrerequisiteReceipt, ID: "t-unknown"}}},
		{name: "unregistered observation", refs: []content.Prerequisite{{Kind: content.PrerequisiteObservation, ID: "o-unknown"}}},
		{name: "unregistered checkpoint", refs: []content.Prerequisite{{Kind: content.PrerequisiteCheckpoint, ID: "cp-unknown"}}},
		{name: "wrong namespace", refs: []content.Prerequisite{{Kind: content.PrerequisiteBoss, ID: "t-freight-pumps"}}},
		{name: "unknown kind", refs: []content.Prerequisite{{Kind: content.PrerequisiteKind("attempt"), ID: "t-freight-pumps"}}},
		{name: "duplicate requirement", refs: []content.Prerequisite{{Kind: content.PrerequisiteReceipt, ID: "t-freight-pumps"}, {Kind: content.PrerequisiteReceipt, ID: "t-freight-pumps"}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, text := levelFixtures(t)
			set.Levels[0].Level.Prerequisites = test.refs

			err := set.Validate(content.Incremental, text)

			if (err == nil) != test.pass {
				t.Fatalf("pass=%v: %v", test.pass, err)
			}
		})
	}
}

func TestLevelValidationRejectsInvalidAuthoredData(t *testing.T) {
	cases := []struct {
		name   string
		change func(*content.LevelSet)
	}{
		{name: "content version", change: func(s *content.LevelSet) { s.ContentVersion = "other" }},
		{name: "schema", change: func(s *content.LevelSet) { s.Levels[0].SchemaVersion = 2 }},
		{name: "unregistered level", change: func(s *content.LevelSet) { s.Levels[0].Level.ID = "unregistered" }},
		{name: "duplicate level", change: func(s *content.LevelSet) { s.Levels = append(s.Levels, s.Levels[0]) }},
		{name: "wrong order", change: func(s *content.LevelSet) { s.Levels[0].Level.Order = 8 }},
		{name: "load group", change: func(s *content.LevelSet) { s.Levels[0].Level.LoadGroup = "shared" }},
		{name: "no sections", change: func(s *content.LevelSet) { s.Levels[0].Level.Sections = nil }},
		{name: "duplicate section", change: func(s *content.LevelSet) { s.Levels[0].Level.Sections[1].ID = s.Levels[0].Level.Sections[0].ID }},
		{name: "duplicate object", change: func(s *content.LevelSet) {
			s.Levels[0].Level.Objects = append(s.Levels[0].Level.Objects, s.Levels[0].Level.Objects[0])
		}},
		{name: "unknown role", change: func(s *content.LevelSet) { s.Levels[0].Level.Objects[0].Role = content.ObjectRole("UNKNOWN") }},
		{name: "object in another section", change: func(s *content.LevelSet) { s.Levels[0].Level.Objects[0].Section = "stairs-work" }},
		{name: "nonfinite position", change: func(s *content.LevelSet) { s.Levels[0].Level.Objects[0].Position.X = math.NaN() }},
		{name: "invalid rectangle", change: func(s *content.LevelSet) { s.Levels[0].Level.Sections[0].Geometry.Floor.Width = -1 }},
		{name: "out of bounds object", change: func(s *content.LevelSet) { s.Levels[0].Level.Objects[0].Bounds.X = 5000 }},
		{name: "unsafe hazard waiting region", change: func(s *content.LevelSet) {
			h := &s.Levels[1].Level.Sections[1].Geometry.Hazards[0]
			h.Waiting = h.Bounds
		}},
		{name: "zero hazard warning", change: func(s *content.LevelSet) { s.Levels[1].Level.Sections[1].Geometry.Hazards[0].WarningMS = 0 }},
		{name: "missing feature", change: func(s *content.LevelSet) { s.Levels[0].Level.Sections[0].Geometry.Routes[0].Feature = "absent" }},
		{name: "missing recovery point", change: func(s *content.LevelSet) { s.Levels[0].Level.Sections[0].Recovery = nil }},
		{name: "missing throw recovery", change: func(s *content.LevelSet) { s.Levels[1].Level.Sections[0].Geometry.Routes[0].Recovery = "absent" }},
		{name: "unknown recovery method", change: func(s *content.LevelSet) {
			s.Levels[0].Level.Sections[0].Recovery[0].Methods[0] = content.RecoveryMethod("fly")
		}},
		{name: "unknown route action", change: func(s *content.LevelSet) {
			s.Levels[0].Level.Sections[0].Geometry.Routes[0].Action = content.RouteAction("fly")
		}},
		{name: "missing task binding", change: func(s *content.LevelSet) { s.Levels[0].Tasks[0].Bindings = s.Levels[0].Tasks[0].Bindings[1:] }},
		{name: "wrong binding role", change: func(s *content.LevelSet) { s.Levels[0].Tasks[0].Bindings[0].Object = "quay-terminal" }},
		{name: "duplicate binding", change: func(s *content.LevelSet) {
			task := &s.Levels[0].Tasks[0]
			task.Bindings = append(task.Bindings, task.Bindings[0])
		}},
		{name: "family mapping", change: func(s *content.LevelSet) { s.Levels[0].Tasks[0].Family = content.FamilyDeposit }},
		{name: "evidence rule", change: func(s *content.LevelSet) { s.Levels[0].Tasks[0].Evidence = content.EvidenceContinuity }},
		{name: "receipt key", change: func(s *content.LevelSet) { s.Levels[0].Tasks[0].ReceiptKey = "t-freight-pumps" }},
		{name: "duplicate task", change: func(s *content.LevelSet) { s.Levels[0].Tasks = append(s.Levels[0].Tasks, s.Levels[0].Tasks[0]) }},
		{name: "task list mismatch", change: func(s *content.LevelSet) { s.Levels[0].Level.TaskIDs = nil }},
		{name: "ordinary closing", change: func(s *content.LevelSet) { s.Levels[4].Tasks[0].Kind = content.TaskOrdinary }},
		{name: "closing fifth family", change: func(s *content.LevelSet) { s.Levels[4].Tasks[0].Family = content.TaskFamily("CLOSING") }},
		{name: "missing timed tolerance", change: func(s *content.LevelSet) { s.Levels[2].Tasks[0].Timed = nil }},
		{name: "negative tolerance", change: func(s *content.LevelSet) { s.Levels[2].Tasks[0].Timed.ToleranceTicks = -1 }},
		{name: "unbounded tolerance", change: func(s *content.LevelSet) { s.Levels[2].Tasks[0].Timed.ToleranceTicks = 120 }},
		{name: "untimed family tolerance", change: func(s *content.LevelSet) { s.Levels[0].Tasks[0].Timed = &content.TimedTolerance{StampedTicks: 120} }},
		{name: "following outside Passage", change: func(s *content.LevelSet) { s.Levels[0].Tasks[0].Following = s.Levels[3].Tasks[0].Following }},
		{name: "missing Passage binding", change: func(s *content.LevelSet) { s.Levels[3].Tasks[0].Following = nil }},
		{name: "wrong following actor", change: func(s *content.LevelSet) { s.Levels[3].Tasks[0].Following.Actor = "quay-crate" }},
		{name: "wrong following gate", change: func(s *content.LevelSet) { s.Levels[3].Tasks[0].Following.Gate = "quay-toll" }},
		{name: "placement following", change: func(s *content.LevelSet) {
			s.Levels[2].Level.Sections[0].Placements[0].State = content.PlacementState("following")
		}},
		{name: "presentation following", change: func(s *content.LevelSet) { s.Levels[0].Level.Objects[0].State = content.StateFollowing }},
		{name: "departure destination", change: func(s *content.LevelSet) { s.Levels[2].Level.Sections[0].Placements[0].Destination = "absent" }},
		{name: "duplicate actor across placements and enemies", change: func(s *content.LevelSet) {
			s.Levels[2].Level.Sections[0].Enemies = []content.EnemyPlacement{{Actor: "loft-adult", Kind: content.EnemyMelee, Bounds: content.Rect{Width: 20, Height: 60}}}
		}},
		{name: "unknown enemy", change: func(s *content.LevelSet) {
			s.Levels[2].Level.Sections[0].Placements = nil
			s.Levels[2].Level.Sections[0].Enemies = []content.EnemyPlacement{{Actor: "loft-adult", Kind: content.EnemyKind("boss"), Bounds: content.Rect{Width: 20, Height: 60}}}
		}},
		{name: "invalid enemy body", change: func(s *content.LevelSet) {
			s.Levels[2].Level.Sections[0].Placements = nil
			s.Levels[2].Level.Sections[0].Enemies = []content.EnemyPlacement{{Actor: "loft-adult", Kind: content.EnemyMelee}}
		}},
		{name: "unknown pickup", change: func(s *content.LevelSet) {
			s.Levels[4].Level.Sections[0].Pickups[0].Kind = content.PickupKind("health-200")
		}},
		{name: "duplicate pickup", change: func(s *content.LevelSet) {
			section := &s.Levels[4].Level.Sections[0]
			section.Pickups = append(section.Pickups, section.Pickups[0])
		}},
		{name: "invalid pickup bounds", change: func(s *content.LevelSet) { s.Levels[4].Level.Sections[0].Pickups[0].Bounds.Height = 0 }},
		{name: "self-dependent observation prerequisite", change: func(s *content.LevelSet) {
			s.Levels[0].Observations[0].Prerequisites = []content.Prerequisite{{Kind: content.PrerequisiteObservation, ID: content.PrerequisiteID(content.ObservationLanternQuay)}}
		}},
		{name: "observation key", change: func(s *content.LevelSet) { s.Levels[0].Observations[0].Key = "o-vault-documents" }},
		{name: "unordered evidence", change: func(s *content.LevelSet) { s.Levels[0].Observations[0].Evidence = []content.EvidenceID{"k02", "k01"} }},
		{name: "evidence inspection order", change: func(s *content.LevelSet) {
			units := s.Levels[0].Scenes[0].Units
			units[0], units[1] = units[1], units[0]
		}},
		{name: "missing scene", change: func(s *content.LevelSet) { s.Levels[0].Observations[0].Scenes = []string{"absent"} }},
		{name: "missing exit observation", change: func(s *content.LevelSet) { s.Levels[0].Level.Exit.Observations = nil }},
		{name: "exit checkpoint identity", change: func(s *content.LevelSet) { s.Levels[0].Level.Exit.Checkpoint = "cp-vault-exit" }},
		{name: "exit destination skips level", change: func(s *content.LevelSet) { s.Levels[0].Level.Exit.NextLevel = "vault" }},
		{name: "missing installed destination anchor", change: func(s *content.LevelSet) { s.Levels[0].Level.Exit.NextAnchor = "unknown-start" }},
		{name: "link anchor in wrong section", change: func(s *content.LevelSet) { s.Levels[0].Level.Links[0].Anchor = "quay-start" }},
		{name: "ending identity", change: func(s *content.LevelSet) { s.Levels[4].Level.Ending.ID = "ending-other" }},
		{name: "missing ending scene", change: func(s *content.LevelSet) { s.Levels[4].Level.Ending.Scene = "absent" }},
		{name: "ending before committed receipt", change: func(s *content.LevelSet) {
			s.Levels[4].Scenes[0].Trigger = content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: "seal-exit"}
		}},
		{name: "closing prerequisite", change: func(s *content.LevelSet) { s.Levels[4].Tasks[0].Prerequisites = s.Levels[4].Tasks[0].Prerequisites[:1] }},
		{name: "relay bound to terminal", change: func(s *content.LevelSet) { s.Levels[4].Level.Objects[2].Role = content.RoleTerminal }},
		{name: "equipment bound to terminal", change: func(s *content.LevelSet) { s.Levels[4].Level.Objects[1].Role = content.RoleTerminal }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, text := levelFixtures(t)
			test.change(set)

			err := set.Validate(content.Incremental, text)

			if !content.ErrInvalid.Has(err) {
				t.Fatalf("want invalid content: %v", err)
			}
		})
	}
}

func TestLevelValidationSceneTriggers(t *testing.T) {
	region := content.Rect{Width: 100, Height: 100}
	cases := []struct {
		name    string
		trigger content.SceneTrigger
		pass    bool
	}{
		{name: "section", trigger: content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: "quay-exit"}, pass: true},
		{name: "region", trigger: content.SceneTrigger{Kind: content.TriggerRegionEntered, Section: "quay-exit", Region: &region}, pass: true},
		{name: "interaction", trigger: content.SceneTrigger{Kind: content.TriggerInteractionCompleted, Section: "quay-exit", Object: "quay-toll"}, pass: true},
		{name: "remove", trigger: content.SceneTrigger{Kind: content.TriggerLimbRemoved, Section: "quay-exit"}, pass: true},
		{name: "replace", trigger: content.SceneTrigger{Kind: content.TriggerLimbReplaced, Section: "quay-exit"}, pass: true},
		{name: "receipt", trigger: content.SceneTrigger{Kind: content.TriggerReceiptCommitted, Section: "quay-exit", Receipt: "t-freight-quay"}, pass: true},
		{name: "another observation", trigger: content.SceneTrigger{Kind: content.TriggerObservationRecorded, Section: "quay-exit", Observation: "o-brass-stairs-evidence"}, pass: true},
		{name: "self-dependent inspection", trigger: content.SceneTrigger{Kind: content.TriggerObservationRecorded, Section: "quay-exit", Observation: "o-lantern-quay-evidence"}},
		{name: "unknown", trigger: content.SceneTrigger{Kind: content.SceneTriggerKind("following"), Section: "quay-exit"}},
		{name: "missing region", trigger: content.SceneTrigger{Kind: content.TriggerRegionEntered, Section: "quay-exit"}},
		{name: "irrelevant object", trigger: content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: "quay-exit", Object: "quay-toll"}},
		{name: "missing object", trigger: content.SceneTrigger{Kind: content.TriggerInteractionCompleted, Section: "quay-exit", Object: "absent"}},
		{name: "unregistered receipt", trigger: content.SceneTrigger{Kind: content.TriggerReceiptCommitted, Section: "quay-exit", Receipt: "t-absent"}},
		{name: "foreign section", trigger: content.SceneTrigger{Kind: content.TriggerSectionEntered, Section: "stairs-exit"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, text := levelFixtures(t)
			set.Levels[0].Scenes[0].Trigger = test.trigger

			err := set.Validate(content.Incremental, text)

			if (err == nil) != test.pass {
				t.Fatalf("pass=%v: %v", test.pass, err)
			}
		})
	}
}

func TestLevelValidationBossPoliciesAndPrerequisites(t *testing.T) {
	cases := []struct {
		name   string
		id     content.EncounterID
		change func(*content.BossSpec)
	}{
		{name: "victory identity", id: content.BossRook, change: func(b *content.BossSpec) { b.VictoryKey = "b-interlock" }},
		{name: "first four receipts", id: content.BossRook, change: func(b *content.BossSpec) { b.Prerequisites = b.Prerequisites[1:] }},
		{name: "all seven receipts", id: content.BossInterlock, change: func(b *content.BossSpec) { b.Prerequisites = b.Prerequisites[1:] }},
		{name: "vault documents", id: content.BossInterlock, change: func(b *content.BossSpec) { b.Prerequisites = b.Prerequisites[:7] }},
		{name: "thresholds", id: content.BossRook, change: func(b *content.BossSpec) { b.Thresholds = [2]int{40, 80} }},
		{name: "no transition", id: content.BossRook, change: func(b *content.BossSpec) { b.TransitionMS = 0 }},
		{name: "no interrupt", id: content.BossRook, change: func(b *content.BossSpec) { b.ThresholdPolicy = content.BossThresholdPolicy("finish-attack") }},
		{name: "live tracking", id: content.BossRook, change: func(b *content.BossSpec) { b.TargetLock = content.BossTargetLock("continuous") }},
		{name: "unguarded", id: content.BossRook, change: func(b *content.BossSpec) { b.Guard = content.BossExposed }},
		{name: "early victory", id: content.BossRook, change: func(b *content.BossSpec) { b.Victory = content.BossVictoryPolicy("zero-health") }},
		{name: "equipment target is not actor", id: content.BossInterlock, change: func(b *content.BossSpec) { b.Body = content.BossBodyActor }},
		{name: "missing arena target", id: content.BossInterlock, change: func(b *content.BossSpec) { b.TargetObject = "absent" }},
		{name: "unregistered boss", id: content.BossInterlock, change: func(b *content.BossSpec) { b.ID = "b-other" }},
		{name: "unknown behavior", id: content.BossRook, change: func(b *content.BossSpec) { b.Attacks[0].Behavior = content.BossAttackBehavior("magic") }},
		{name: "no telegraph", id: content.BossRook, change: func(b *content.BossSpec) { b.Attacks[0].TelegraphMS = 0 }},
		{name: "no projectile speed", id: content.BossRook, change: func(b *content.BossSpec) { b.Attacks[1].ProjectileSpeed = 0 }},
		{name: "release sequence outside active interval", id: content.BossRook, change: func(b *content.BossSpec) { b.Attacks[0].ReleaseCount = 3; b.Attacks[0].ReleaseIntervalMS = 100 }},
		{name: "unknown target", id: content.BossRook, change: func(b *content.BossSpec) { b.Attacks[0].Target = content.BossTargetKind("unknown") }},
		{name: "invalid recovery", id: content.BossRook, change: func(b *content.BossSpec) { b.Attacks[0].Recovery.Exposure = content.BossExposure("always") }},
		{name: "no exposed recovery", id: content.BossRook, change: func(b *content.BossSpec) { b.Attacks[0].Recovery.Exposure = content.BossProtected }},
		{name: "unresolved attack", id: content.BossRook, change: func(b *content.BossSpec) { b.Phases[0].Attacks = []string{"absent"} }},
		{name: "unknown relay", id: content.BossRook, change: func(b *content.BossSpec) { b.Phases[2].RequiredRelays = []content.ObjectID{"absent"} }},
		{name: "restraint relay required", id: content.BossRook, change: func(b *content.BossSpec) { b.Phases[2].RequiredRelays = nil }},
		{name: "restraint barrier required", id: content.BossRook, change: func(b *content.BossSpec) { b.Phases[2].Barrier = "" }},
		{name: "distraction cannot cut relay", id: content.BossRook, change: func(b *content.BossSpec) {
			b.Relays[0].Actions = []content.RelayAction{content.RelayAction("distraction")}
		}},
		{name: "missing physical actions", id: content.BossRook, change: func(b *content.BossSpec) { b.Relays[0].Actions = nil }},
		{name: "duplicate relay", id: content.BossRook, change: func(b *content.BossSpec) { b.Relays = append(b.Relays, b.Relays[0]) }},
		{name: "phase count", id: content.BossRook, change: func(b *content.BossSpec) { b.Phases[2] = content.BossPhaseSpec{} }},
		{name: "interlock relay required", id: content.BossInterlock, change: func(b *content.BossSpec) { b.Phases[1].RequiredRelays = nil }},
		{name: "interlock alternation", id: content.BossInterlock, change: func(b *content.BossSpec) { b.Phases[2].Order = content.BossRepeat }},
		{name: "alternation pair", id: content.BossInterlock, change: func(b *content.BossSpec) { b.Phases[2].Attacks = []string{"sweep", "sweep"} }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, text := levelFixtures(t)
			for i := range set.Bosses {
				if set.Bosses[i].ID == test.id {
					test.change(&set.Bosses[i])
				}
			}

			err := set.Validate(content.Incremental, text)

			if !content.ErrInvalid.Has(err) {
				t.Fatalf("want invalid boss: %v", err)
			}
		})
	}
}

func TestCompleteLevelValidationRequiredInventory(t *testing.T) {
	cases := []struct {
		name   string
		change func(*content.LevelSet)
	}{
		{name: "missing level", change: func(s *content.LevelSet) { s.Levels = s.Levels[:len(s.Levels)-1] }},
		{name: "extra level", change: func(s *content.LevelSet) { s.Levels = append(s.Levels, s.Levels[0]) }},
		{name: "missing ordinary ticket", change: func(s *content.LevelSet) { s.Levels[0].Tasks = nil; s.Levels[0].Level.TaskIDs = nil }},
		{name: "extra ordinary ticket", change: func(s *content.LevelSet) {
			task := s.Levels[0].Tasks[0]
			task.ID = "t-extra"
			task.ReceiptKey = task.ID
			s.Levels[0].Tasks = append(s.Levels[0].Tasks, task)
		}},
		{name: "missing boss", change: func(s *content.LevelSet) { s.Bosses = s.Bosses[:1] }},
		{name: "extra boss", change: func(s *content.LevelSet) { s.Bosses = append(s.Bosses, s.Bosses[0]) }},
		{name: "missing closing", change: func(s *content.LevelSet) {
			d := levelDocument(t, s, content.LevelClosingSeal)
			d.Tasks = nil
			d.Level.TaskIDs = nil
		}},
		{name: "missing declaration", change: func(s *content.LevelSet) {
			d := levelDocument(t, s, content.LevelVault)
			d.Observations = d.Observations[:1]
		}},
		{name: "missing ending", change: func(s *content.LevelSet) { levelDocument(t, s, content.LevelClosingSeal).Level.Ending = nil }},
		{name: "extra ending", change: func(s *content.LevelSet) {
			s.Levels[0].Level.Ending = levelDocument(t, s, content.LevelClosingSeal).Level.Ending
		}},
		{name: "unresolved reference", change: func(s *content.LevelSet) {
			s.Levels[0].Level.Prerequisites = []content.Prerequisite{{Kind: content.PrerequisiteObservation, ID: "o-unregistered"}}
		}},
		{name: "post boss Passage requirement", change: func(s *content.LevelSet) {
			levelDocument(t, s, content.LevelCountingHouseGate).Tasks[0].Prerequisites = nil
		}},
		{name: "missing committed interlock", change: func(s *content.LevelSet) {
			d := levelDocument(t, s, content.LevelClosingSeal)
			d.Tasks[0].Prerequisites = d.Tasks[0].Prerequisites[1:]
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, err := contenttest.Complete(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			text, err := contenttest.Texts(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			test.change(set)

			err = set.Validate(content.Complete, text)

			if !content.ErrInvalid.Has(err) {
				t.Fatalf("want incomplete or invalid campaign: %v", err)
			}
		})
	}
}

func TestLevelValidationSceneUnits(t *testing.T) {
	cases := []struct {
		name string
		unit content.LevelSceneUnit
		pass bool
	}{
		{name: "dialogue", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitDialogue, Text: "TXT-FIXTURE-EVIDENCE", Speaker: "CHR-SOL"}, pass: true},
		{name: "caption", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitCaption, Text: "TXT-FIXTURE-EVIDENCE", Perceiver: "CHR-SOL"}, pass: true},
		{name: "document", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"}, pass: true},
		{name: "dialogue without speaker", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitDialogue, Text: "TXT-FIXTURE-EVIDENCE"}},
		{name: "caption without perceiver", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitCaption, Text: "TXT-FIXTURE-EVIDENCE"}},
		{name: "lowercase speaker", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitDialogue, Text: "TXT-FIXTURE-EVIDENCE", Speaker: "sol"}},
		{name: "irrelevant speaker", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE", Speaker: "CHR-SOL"}},
		{name: "missing text", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitDocument, Text: "TXT-MISSING"}},
		{name: "unknown unit", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.SceneUnitKind("sound"), Text: "TXT-FIXTURE-EVIDENCE"}},
		{name: "invalid identity", unit: content.LevelSceneUnit{ID: "BAD", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"}},
		{name: "duplicate identity", unit: content.LevelSceneUnit{ID: "quay-first", Kind: content.UnitDocument, Text: "TXT-FIXTURE-EVIDENCE"}},
		{name: "unregistered evidence", unit: content.LevelSceneUnit{ID: "extra-unit", Kind: content.UnitEvidence, Text: "TXT-FIXTURE-EVIDENCE", Evidence: "k18"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			set, text := levelFixtures(t)
			scene := &set.Levels[0].Scenes[0]
			scene.Units = append(scene.Units, test.unit)

			err := set.Validate(content.Incremental, text)

			if (err == nil) != test.pass {
				t.Fatalf("pass=%v: %v", test.pass, err)
			}
		})
	}
}

func TestLevelValidationSuppliedOwnerMustResolve(t *testing.T) {
	set, text := levelFixtures(t)
	set.Levels[0].Tasks = nil
	set.Levels[0].Level.TaskIDs = nil

	err := set.Validate(content.Incremental, text)

	if !errors.Is(err, content.ErrMissingReference) {
		t.Fatalf("present level cannot defer its missing receipt: %v", err)
	}
}

func TestLevelValidationIsReadOnly(t *testing.T) {
	set, text := levelFixtures(t)
	before, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}

	err = set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}

	after, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("validation mutated caller data")
	}
}

func TestLevelValidationOrdinaryEnemiesAndBossHazards(t *testing.T) {
	set, text := levelFixtures(t)
	section := &set.Levels[2].Level.Sections[0]
	section.Placements = nil
	section.Enemies = []content.EnemyPlacement{{Actor: "loft-adult", Kind: content.EnemyRanged, Bounds: content.Rect{X: 300, Width: 20, Height: 60}}}
	for i := range set.Bosses {
		if set.Bosses[i].ID == content.BossInterlock {
			set.Bosses[i].Attacks[0].Behavior = content.BossFloorBarrier
			set.Bosses[i].Attacks[0].Hazard = &content.BayHazard{Bounds: content.Rect{X: 300, Width: 200, Height: 100}, Waiting: content.Rect{Width: 100, Height: 120}, WarningMS: 700, ActiveMS: 100, InactiveMS: 1000}
			set.Bosses[i].Attacks[1].Behavior = content.BossZoneAttack
		}
	}

	err := set.Validate(content.Incremental, text)
	if err != nil {
		t.Fatal(err)
	}

	if set.Bosses[0].Attacks[0].Behavior != content.BossFloorBarrier || section.Enemies[0].Kind != content.EnemyRanged {
		t.Fatal("validation altered authored behavior selection")
	}
}

func levelFixtures(t *testing.T) (*content.LevelSet, contenttest.TextResolver) {
	t.Helper()
	set, err := content.LoadLevels(t.Context(), contenttest.FS())
	if err != nil {
		t.Fatal(err)
	}
	text, err := contenttest.Texts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return set, text
}

func levelDocument(t *testing.T, set *content.LevelSet, id content.LocationID) *content.LevelDocument {
	t.Helper()
	for i := range set.Levels {
		if set.Levels[i].Level.ID == id {
			return &set.Levels[i]
		}
	}
	t.Fatalf("missing fixture level %s", id)
	return nil
}
