# Authored encounter execution

The level campaign's frozen, validated `BossSpec` is installed by `NewLevelWorld` when its section is built. The loader discovers boss documents through `content.LoadLevels`; simulation does not open files or select an encounter by a hard-coded institution identity. See [data-contract](data-contract.md) for schema, canonical identities and validation modes. Shipped Rook and interlock documents belong to their level authors; the display-free executor tests consume `contenttest` fixtures.

## Entry points and publication

Use `StepLevel(ctx, ServiceCommand)` for level sections, including arenas. `NewBossArena` also accepts an authored boss world; its `Step` delegates to `StepLevel`, retaining level hazards and scene events. `StepBoss` remains available for an isolated object/combat tick. It uses the same stage machine; callers that need level hazard and scene processing use the level entry point. The constructor starts no work. Committed prerequisites gate the dormant-to-telegraph transition, and declared recovery regions stay protected.

`Boss`, `BossArena.View`, `PrepareBoss` and `AcknowledgeBoss` retain their public contracts. The boss view additionally exposes maximum health, actor/equipment body, target object, attack/relay catalogue markers, typed state, optional timed hazard, and the physical restraint envelope. Views and prediction copies own their mutable slices. Targets bind object IDs, independently of the arena section ID and durable boss ID. Equipment uses the marked PADDLE, CAMERA or FUSE housing without also installing a service receptor at that volume. The public terminal is not a combat target.

At zero health, attack projectiles and damage stop, the boss enters pending, and the level refuses ticks and competing progress proposals. `PrepareBoss` uses the latest acknowledged level snapshot, including any local checkpoint saved after arena construction. A failed save or a different campaign, sequence or snapshot leaves the victory pending. Only `AcknowledgeBoss` for the exact proposal publishes defeated state, updates the level's committed snapshot and refreshes committed gates. Restart without that save restores an unfinished encounter at full health; committed victory restores defeated. Level campaign snapshots contain no gameplay-death incident operation; a same-tick player death does not add an incompatible incident to the level's victory proposal.

## Attack geometry and clocks

Every attack tracks its marker through telegraph and samples its target once at the final post-movement telegraph boundary. All releases share that locked point. `bounds` is the marked envelope: area is fixed; lane tracks horizontal position; position/trajectories centre the envelope on the sampled aim point; half selects one half of the envelope; level samples its vertical centre. These selections never track the player after lock.

- `hook-sweep` and `powered-sweep` move a thin contact volume continuously across the marked envelope using swept player contact.
- `thrown-weight` releases a physical, swept ballistic weight using the retained projectile gravity; its initial trajectory aims at the locked point.
- `ranged` releases straight swept projectiles at the locked point. Release count, interval, speed and damage are authored. Quantized 120 Hz release schedules must fit inside the authored active interval.
- `floor-barrier`, `zone` and a selectable `restraint-barrier` attack activate their marked volume. An optional `hazard` supplies its warning/active/inactive/offset cycle and waiting region. Its clock starts with telegraph; only active-stage active windows deal damage. Recovery and transition never retain an attack hazard.

Shots terminate at first terrain, protected-region or player contact, or at their bounded lifetime. The active stage lasts at least its authored duration and until its released projectiles finish; recovery cannot begin while an old shot remains damaging. Damage uses the retained hit ordering, ordinary immunity, evade and collision rules. Health thresholds interrupt attacks, clear their projectiles and locks, and run each intervening protected transition even if an impact crossed both thresholds.

## Recovery, relays and restraint

The boss is damageable only in recovery with `exposure: exposed` and no live required relay. Phase requirements and the current attack's recovery requirements are combined. Relay damage persists between attacks; phase entry resets relay health from its spec. Distraction timers never satisfy this guard. Only a declared physical action damages a relay: retained melee, a direct tally-projectile impact, or a thrown limb. Projectile damage remains 8 and thrown limb/melee damage follows the retained body rules. Undeclared actions can collide but do not disable the relay. Cutting the last relay during recovery grants the full authored exposed opportunity rather than consuming the remainder of its protected timer.

Rook's final phase selects `barrier: restraint-barrier` while repeating learned attacks. It places a solid restraint at the boss target's volume; an optional restraint attack can supply a wider authored envelope. At least one learned sweep or throw must remain in that phase. Live required relays sustain this solid; disabling them removes it. The solid is never materialized around the player or a loose limb, and does not block the boss's own outgoing shots. Loose limbs and RF-12 proof bindings remain owned by the retained limb/service machinery. No retrieval, regeneration or reset shortcut bypasses unsaved evidence.

The interlock's final `alternate` order cycles its learned pair through the same timers and stage machine, without an extra minigame or deadline. Actor/equipment identity affects binding, not a separate combat system. No third boss is introduced.

## Verification boundary

`levelboss_test.go` exercises fixture-defined attacks, visible warnings, end-of-telegraph locking and repeated releases, physical restraint, timed hazard windows, all phases and alternation, threshold interruption, protected/exposed recovery, relay action restrictions and distraction refusal, equipment targets, prediction rollback, pending victory, exact acknowledgment and restart. `bossadapter_test.go` covers isolated stage adaptation and deterministic release validation. The pinned-mechanics and RF-12 tests remain effective on the level-world fixtures; tests specific to unshipped encounters are not runtime contracts.

These are display-free source tests, not human or native playthrough approval, encounter balancing approval, first-frame/body-rig/scale/UI acceptance, or production media acceptance. Execution results belong to the check logs; the writer has no command runner and claims no formatter, lint, build, vet or test execution. The committed manifest is not regenerated by this work.
