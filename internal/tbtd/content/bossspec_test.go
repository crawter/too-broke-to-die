// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"testing"
)

const rookSpecJSON = `{
  "schema_version":1,"id":"b-rook","level":"counting-house-gate","section":"counting-house-gate-arena",
  "anchor":"rook-safe","name":"TXT-ROOK-NAME","body":"actor","target_object":"rook",
  "victory_key":"b-rook","victory":"exact-save","prerequisites":[{"kind":"receipt","id":"t-passage-pier"}],
  "health":420,"thresholds":[294,147],"threshold_policy":"interrupt-attack","transition_ms":1000,
  "target_lock":"telegraph-end","guard":"protected",
  "attacks":[
    {"id":"rook-hook","behavior":"hook-sweep","target":"area","marker":"TXT-ROOK-HOOK","bounds":{"x":100,"y":0,"width":240,"height":100},"telegraph_ms":700,"active_ms":200,"damage":24,"release_count":1,"recovery":{"duration_ms":1400,"exposure":"exposed","required_relays":[]}},
    {"id":"rook-weight","behavior":"thrown-weight","target":"position","marker":"TXT-ROOK-WEIGHT","bounds":{"x":0,"y":0,"width":40,"height":40},"telegraph_ms":1100,"active_ms":300,"damage":35,"projectile_speed":360,"release_count":2,"release_interval_ms":100,"recovery":{"duration_ms":1800,"exposure":"exposed","required_relays":[]}}
  ],
  "relays":[{"object":"restraint-relay","health":44,"marker":"TXT-ROOK-RELAY","actions":["melee","projectile","thrown-limb"]}],
  "phases":[
    {"attacks":["rook-hook"],"order":"repeat","required_relays":[]},
    {"attacks":["rook-weight"],"order":"repeat","required_relays":[]},
    {"attacks":["rook-hook","rook-weight"],"order":"repeat","barrier":"restraint-barrier","required_relays":["restraint-relay"]}
  ]
}`

const interlockSpecJSON = `{
  "schema_version":1,"id":"b-interlock","level":"closing-seal","section":"closing-seal-arena",
  "anchor":"interlock-safe","name":"TXT-INTERLOCK-NAME","body":"equipment","target_object":"maintenance-housing",
  "victory_key":"b-interlock","victory":"exact-save","prerequisites":[{"kind":"observation","id":"o-vault-documents"}],
  "health":420,"thresholds":[294,147],"threshold_policy":"interrupt-attack","transition_ms":1000,
  "target_lock":"telegraph-end","guard":"protected",
  "attacks":[
    {"id":"powered-arm","behavior":"powered-sweep","target":"lane","marker":"TXT-INTERLOCK-SWEEP","bounds":{"x":100,"y":0,"width":280,"height":100},"telegraph_ms":700,"active_ms":200,"damage":24,"release_count":1,"recovery":{"duration_ms":1500,"exposure":"exposed","required_relays":[]}},
    {"id":"floor-restraint","behavior":"floor-barrier","target":"area","marker":"TXT-INTERLOCK-FLOOR","bounds":{"x":300,"y":0,"width":160,"height":40},"telegraph_ms":1100,"active_ms":800,"damage":35,"release_count":1,
      "hazard":{"Bounds":{"x":300,"y":0,"width":160,"height":40},"Waiting":{"x":200,"y":0,"width":80,"height":100},"WarningMS":1100,"ActiveMS":800,"InactiveMS":1600,"OffsetMS":0,"Lethal":false},
      "recovery":{"duration_ms":1600,"exposure":"exposed","required_relays":["power-relay"]}},
    {"id":"ranged-restraint","behavior":"ranged","target":"position","marker":"TXT-INTERLOCK-RANGED","bounds":{"x":0,"y":0,"width":40,"height":40},"telegraph_ms":1100,"active_ms":300,"damage":35,"projectile_speed":360,"release_count":1,"recovery":{"duration_ms":1800,"exposure":"exposed","required_relays":["power-relay"]}},
    {"id":"zone-restraint","behavior":"zone","target":"area","marker":"TXT-INTERLOCK-ZONE","bounds":{"x":500,"y":0,"width":160,"height":100},"telegraph_ms":700,"active_ms":300,"damage":24,"release_count":1,"recovery":{"duration_ms":1600,"exposure":"exposed","required_relays":["power-relay"]}}
  ],
  "relays":[{"object":"power-relay","health":44,"marker":"TXT-INTERLOCK-RELAY","actions":["projectile"]}],
  "phases":[
    {"attacks":["powered-arm","floor-restraint"],"order":"repeat","required_relays":[]},
    {"attacks":["ranged-restraint","zone-restraint"],"order":"repeat","required_relays":["power-relay"]},
    {"attacks":["powered-arm","ranged-restraint"],"order":"alternate","required_relays":["power-relay"]}
  ]
}`

func TestRookBossDataJSONContract(t *testing.T) {
	source := rookSpecJSON

	boss := roundTripAuthoredJSON[BossSpec](t, source)

	if boss.ID != "b-rook" || boss.VictoryKey != boss.ID || boss.Body != BossBodyActor || boss.Victory != BossVictoryExactSave {
		t.Fatal("boss identity, body or acknowledgment policy lost")
	}
	if boss.TargetLock != BossLockTelegraphEnd || boss.ThresholdPolicy != BossInterruptAttack || boss.Thresholds != [2]int{294, 147} || boss.Guard != BossProtected {
		t.Fatal("target locking, interruption or protection data lost")
	}
	if boss.Attacks[0].Behavior != BossHookSweep || boss.Attacks[1].Behavior != BossThrownWeight || boss.Attacks[1].Recovery.Exposure != BossExposed {
		t.Fatal("attack or recovery selection lost")
	}
	if boss.Phases[2].Barrier != BossRestraintBarrier || boss.Phases[2].RequiredRelays[0] != "restraint-relay" || len(boss.Relays[0].Actions) != 3 {
		t.Fatal("relay-protected phase data lost")
	}
}

func TestInterlockBossDataJSONContract(t *testing.T) {
	source := interlockSpecJSON

	boss := roundTripAuthoredJSON[BossSpec](t, source)

	if boss.Body != BossBodyEquipment || boss.TargetObject != "maintenance-housing" || boss.Phases[2].Order != BossAlternate {
		t.Fatal("equipment target or alternation data lost")
	}
	if boss.Attacks[0].Behavior != BossPoweredSweep || boss.Attacks[1].Behavior != BossFloorBarrier || boss.Attacks[2].Behavior != BossRangedAttack || boss.Attacks[3].Behavior != BossZoneAttack {
		t.Fatal("data-selectable attack vocabulary lost")
	}
	if boss.Attacks[1].Hazard.WarningMS != 1100 || boss.Attacks[1].Hazard.ActiveMS != 800 || boss.Attacks[1].Recovery.RequiredRelays[0] != "power-relay" {
		t.Fatal("timed barrier or recovery relay binding lost")
	}
	if len(boss.Relays[0].Actions) != 1 || boss.Relays[0].Actions[0] != RelayProjectile {
		t.Fatal("relay requires a physical target action")
	}
}
