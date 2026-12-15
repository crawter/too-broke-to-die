# Authored campaign data contract

This contract implements the supplied accepted Revision 4 digest for **The Last Receipt**. The PDD at `e194cd53ac8d` is unavailable in this checkout and was not read. This is an engine/data contract, not a replacement screenplay or creative plan. The internal Go module and package names remain unchanged.

## Ownership and availability

`internal/tbtd/content/registry.go` owns canonical identities and minimum prerequisites. `levelmodel.go`, `bossspec.go` and `keys.go` own the serializable input types and semantic vocabularies. These models coexist with the retained definitions, campaign and boss models until retirement. They do not change simulation constants, run combat, acknowledge saves, load files, validate an entire campaign or grant progress merely by decoding JSON.

`LoadLevels(ctx, fs.FS) (*LevelSet, error)` discovers and strictly decodes documents; `(*LevelSet).Validate(mode, resolver)` checks authored semantics and references. Call both before constructing a campaign or world. The consuming boundary declares exactly:

```go
type TextResolver interface {
    Entry(id string) (TextEntry, bool)
}
```

A nil resolver is invalid. Missing text produces `ErrMissingReference`; validation checks existence, not wording. English-catalogue supplies the resolver through the existing Entry method, without a dependency from the loader to a concrete catalogue. Campaign-core takes the registry, typed prerequisites and LevelSet through that loader. Sim-levels takes sections, objects, hazards, recovery and task bindings; boss-engine takes BossSpec; session-levels takes scenes, observations, exit/checkpoint and typed keys. Later level authors and campaign-assembly consume this registry without modifying it. Asset-binding owns asset records and bindings; there is deliberately no asset list in a level.

## Files, encoding and validation modes

- Level document: `content/data/levels/<level-id>.json`, represented by `LevelDocument`.
- Boss document: `content/data/bosses/b-rook.json` or `b-interlock.json`, represented directly by `BossSpec`.
- Both authored document kinds use `schema_version: 1` (`LevelSchemaVersion`). This is independent of the asset manifest's schema version.
- `LevelSet` holds `content_version`, `levels` (level documents), and `bosses` (boss specs). `ProductContentVersion` is `the-last-receipt-1`; registry access returns fresh storage, including nested slices.
- English text: shared `content/catalogue/en/*.json` and discovered `content/catalogue/en/levels/<level-id>.json` files. Their document shape remains `{"schema_version":1,"entries":[{"id":"TXT-VAULT-NAME","text":"Vault","ref":"vault"}]}`. Optional `speaker` is an uppercase `CHR-` identity. Per-level filename and every entry's `ref` equal the level ID. Duplicate keys or entries, unknown fields, invalid UTF-8, invalid surrogate escapes and malformed documents fail at the loading boundary.
- Per-level authored data is not an asset-manifest input. This model change does not regenerate the committed manifest or alter read-only `VerifyMode` / `VerifyManifest` contracts.

`Incremental` validates supplied data, ownership, text and references. A registered cross-level reference may target an absent later level; an unregistered reference is never allowed. References into present data must resolve. `Complete` (Mode value 2) requires every reference to resolve and exactly ten levels, seven ordinary tickets, two bosses, the separate declaration observation, one closing certification and one ending. The existing `Full` definition-validation mode keeps its meaning and value. Directory discovery and these LevelSet validation behaviors belong to level-loader, not to struct unmarshaling.

The loading boundary rejects duplicate keys, unknown or incorrectly cased fields, missing required fields, null values, malformed UTF-8/surrogates, trailing JSON and wrong fixed-array lengths. Optional fields use their model's `omitempty` tags. Filenames must equal the decoded level or boss identity. Missing directories are empty inventories; direct `.json` children are discovered, not subdirectories. Levels are returned in campaign order (identity breaks ties), bosses by identity. During coexistence only the four exact retained boss filenames (`church.json`, `hospital.json`, `institute.json`, `ministry.json`) remain exclusively with the ServiceBays loader; other JSON children are strictly decoded here.

`LevelSet.Validate` checks enum values, section/anchor/object ownership, unique identities, ordered evidence, finite geometry, positive dimensions/timings, tolerance bounds, phase/attack/relay references, and all text keys. It refuses nil (including typed-nil) resolvers and preserves caller-owned data. This is structural/reference validation, not proof of physical traversability or runtime save acknowledgment. JSON round-trip tests alone establish only representation.

## Identity and canonical inventory

Authored IDs are lowercase ASCII letters/digits separated by single hyphens; the first character is a letter, no empty component, maximum 160 bytes. Single-component IDs such as `vault` and `k01` are valid. `L1`–`L10` and section-number labels are documentation labels, not runtime IDs. Presentation keys remain uppercase with the existing catalogue prefixes (`TXT`, `DLG`, `TUT`, `CAP`, and the retained presentation namespaces).

| Meaning | Go identity |
| --- | --- |
| Level | LocationID |
| Section or boss | EncounterID |
| Task and receipt | DeedID |
| Safe anchor | AnchorID |
| Ending | EndingID |
| Durable observation | ObservationID |
| Durable level-exit checkpoint | CheckpointID |
| Ordered clue | EvidenceID |
| Asset load group | LoadGroupID |

Existing uppercase definition patterns remain accepted during coexistence. `ValidCampaignID` is syntax-only; it does not assert registry membership. New level scenes/units use that grammar; the old Scene validator retains its uppercase scene/unit contract. No new uppercase narrative milestones are introduced.

| Order | Level | Ordinary task / retained code | Boss | Exit checkpoint |
| --- | --- | --- | --- | --- |
| 1 | lantern-quay | t-freight-quay / SUP | — | cp-lantern-quay-exit |
| 2 | brass-stairs | t-deposit-stairs / UTL | — | cp-brass-stairs-exit |
| 3 | tally-loft | t-witness-loft / PRV | — | cp-tally-loft-exit |
| 4 | pier-nine | t-passage-pier / RES | — | cp-pier-nine-exit |
| 5 | counting-house-gate | t-passage-gate / RES | b-rook | cp-counting-house-gate-exit |
| 6 | suture-annex | — | — | cp-suture-annex-exit |
| 7 | drowned-pumps | t-freight-pumps / SUP | — | cp-drowned-pumps-exit |
| 8 | counting-house-hall | — | — | cp-counting-house-hall-exit |
| 9 | vault | t-witness-vault / PRV | — | cp-vault-exit |
| 10 | closing-seal | — | b-interlock | — |

Freight = supply (`SUP`), Deposit = utility (`UTL`), Passage = rescue (`RES`), Witnessed Act = privacy (`PRV`). `t-closing-seal` has `kind: closing`, `family: END`; END is not a fifth service family. Other tasks have `kind: ordinary`. The ending is `ending-dispute-registered`, owned by closing-seal. Every level has exactly its registered `level-<level-id>` load group. Resources load from `shared` plus the current level group, not a group named by free text in a scene.

| Level | Observation | Evidence, in order |
| --- | --- | --- |
| lantern-quay | o-lantern-quay-evidence | k01, k02 |
| brass-stairs | o-brass-stairs-evidence | k03, k04 |
| tally-loft | o-tally-loft-evidence | k05, k06 |
| pier-nine | o-pier-nine-evidence | k07, k08 |
| counting-house-gate | o-counting-house-gate-evidence | k09 |
| suture-annex | o-suture-annex-evidence | k10, k11 |
| drowned-pumps | o-drowned-pumps-evidence | k12, k13 |
| counting-house-hall | o-counting-house-hall-evidence | k14 |
| vault | o-vault-documents | k15, k16 |
| vault | o-vault-declaration | k17 |

`o-vault-documents` means the three-document inspection is complete, not simply that one document was displayed. `o-vault-declaration` is a separate safe interaction in Vault, not a ticket or an observation authored in Closing Seal.

## Prerequisites and durable identity

A prerequisite is `{"kind":"receipt","id":"t-freight-quay"}`. Kinds are `receipt`, `boss`, `observation`, `checkpoint`. The paired PrerequisiteID is meaningful only in its kind's namespace (`t-`, `b-`, `o-`, `cp-`, respectively). `Prerequisite.Validate` checks kind and syntax; registry/reference checking is separate. `SplitPrerequisites` rejects malformed input without returning a partial result, preserves order within each namespace, and never rewrites IDs:

- Receipt → PrerequisiteSet.Prerequisites → retained `Deed.Prerequisites`.
- Boss → PrerequisiteSet.Defeated → retained `Deed.Defeated`.
- Observation → PrerequisiteSet.Observations; checkpoint → PrerequisiteSet.Checkpoints, for campaign generalization's durable requirements. Neither is an old NarrativeID.

Receipt keys equal task IDs; boss victory keys equal boss IDs; observation keys equal observation IDs. A prerequisite always requires a committed record. Evidence-ready, pending, failed or mismatched saves are insufficient.

Canonical minimum requirements in Registry:

- `b-rook`: receipts `t-freight-quay`, `t-deposit-stairs`, `t-witness-loft`, `t-passage-pier`.
- `t-passage-gate`: committed `b-rook`.
- `b-interlock`: all seven ordinary receipt IDs plus `o-vault-documents`.
- `t-closing-seal`: committed `b-interlock` plus `o-vault-declaration`.

Level order and checkpoints supply route progression; the registry's task/boss lists are minimum requirements, not a replacement for authored level gates. Emergency batches are not part of this model. The runtime must never insert an extra encounter before the post-Rook Passage.

## Level document fields

The top-level fields are `schema_version`, `level`, `tasks`, `observations`, `scenes`. Required empty collections should be authored as `[]`, not `null`; optional fields marked `omitempty` are omitted when absent.

| Record | Fields and meaning |
| --- | --- |
| Level | `id`, `order`, `name` (text key), `goal` (ObjectiveKey), `load_group`, `prerequisites`, `sections`, `objects`, `safe_anchors`, `links`, `task_ids`, optional `boss`, `exit`, optional `ending` |
| LevelSection | `id`, `name`, `risk` (text keys), `geometry`, noncombatant `placements`, optional `enemies`, optional `pickups`, `gates`, `recovery` |
| EnemyPlacement | `actor` (ObjectID), `kind` (`melee` or `ranged`), initial body `bounds`; explicitly selects ordinary combat |
| PickupPlacement | `id` (ObjectID), `kind` (`medical`), collection `bounds`; no authored health amount or collected state |
| SectionGeometry | `bounds`, `floor`, `solids`, `one_way`, `lethal`, `hazards`, `features`, `colliders`, `routes` |
| LevelObject | `id`, `section`, retained `role`, `position`, `bounds`, `presentation` (text key), optional typed `state` |
| Anchor | retained shape: `id`, `encounter` (section), `x`, `y`; bottom-centre spawn |
| SectionLink | `from`, `to` (local sections), `region`, destination `anchor`, `prerequisites` |
| RouteGate | `object`, `bounds`, `prerequisites`; opens on committed requirements |
| RequiredRoute | `feature` (named geometry), `action` (`gap` or `throw`), `recovery` (anchor) |
| RecoveryPoint | `anchor`, safe `bounds`, `methods` (`retrieve`, `regenerate`, `reset`) |
| LevelExit | `section`, `region`, optional `interaction` object, optional `next_level` / `next_anchor`, optional `checkpoint`, `prerequisites`, required `observations` |
| LevelEnding | `id`, `closing` (task), `text` (presentation key), `scene` (local scene ID) |

Two or three short sections give one practical goal, readable risk and exit. Required gaps/throws must name a declared safe recovery point. Recovery reuses loose-limb retrieval, regeneration and attempt reset; it never bypasses unsaved evidence protection.

Geometry reuses Rect (`x`, `y`, `width`, `height`), GeometryPoint (`x`, `y`), BayFeature (`id`, `x`, `y`, `width`, `height`) and BayCollider (`id`, `kind`, `bounds`). Coordinates are world pixels, Y upward; durations are integer milliseconds unless a field explicitly says ticks. The deterministic simulation remains 120 Hz.

**BayHazard is reused without changing its inherited JSON representation**: `Bounds`, `Waiting`, `WarningMS`, `ActiveMS`, `InactiveMS`, `OffsetMS`, `Lethal` (capitalized). Nested rectangles still use lowercase Rect fields. Warning precedes active danger; inactive and offset declare the safe cycle window. Waiting is the marked safe area before it. Both section `hazards` and boss attack `hazard` use this exact shape. Other authored fields use the snake_case tags in their Go declarations.

## Tasks, placement and evidence protection

TaskSpec fields: `id`, `kind`, `family`, `section`, `anchor`, `title`, `objective`, `bindings`, `prerequisites`, `evidence`, `receipt_key`, `receipt_text`, optional `timed`, optional `following`. `bindings` entries are `{"role":"PLATE","object":"grille-plate"}` using existing ObjectRole values. Evidence rules are `delivery`, `continuity`, `passage`, `timed-act`, `closing`. Freight binds TROLLEY, PAD and TERMINAL (optional CRUSHER); Deposit binds the PADDLE receiver, SWITCH and TERMINAL (optional FUSE); Passage binds ACTOR, PLATE, GATE, LATCH, REFUGE and TERMINAL (optional CRATE); Witnessed Act binds RECORDER, CAMERA and TERMINAL; closing binds only TERMINAL. Role bindings must match local objects in the task's section, without duplicate roles or roles outside that contract. A timed act's `timed` record has `stamped_ticks` and `tolerance_ticks` (positive stamp, nonnegative tolerance smaller than the stamp). Compare measured elapsed ticks against the stamped interval and authored tolerance; equipment certification says nothing about the truth of historical clearance, consent, signature or ignition cause.

ActorPlacement has `actor`, `position`, `state` (`placed`, `waiting`, `departing`), optional `destination` (safe anchor for off-screen departure). It enables neither combat nor following. Ordinary enemies are explicitly authored in the section's optional `enemies` collection as EnemyPlacement records. `kind: melee` selects the retained approach, strike telegraph, attack and recovery contract; `kind: ranged` selects distance-maintaining projectile attacks. The simulation adapter maps these to the retained MELEE and RANGED enemy kinds without deriving behavior from actor names. A distant, nonattacking Rook belongs only in `placements`, while an attacking guard belongs in `enemies`. Loader validation must reject unknown enemy kinds, invalid body bounds and actor identities duplicated across these collections.

The section's optional `pickups` collection declares PickupPlacement records, for example `{"id":"arena-medical","kind":"medical","bounds":{"x":320,"y":0,"width":24,"height":24}}`. Medical pickups use the retained single-use +25 healing capped at 100; authors cannot retune the amount or pre-author collected state. Full-health contact leaves the pickup available. The simulation adapter maps these records to the retained medical-pickup primitive. Loader validation must check pickup kind, unique identity and valid collection bounds. Health pickups and existing refill objects can therefore be placed before an arena independently of combatants and noncombatants.

Actor placement and ordinary-enemy selection do not enable Passage following. A Passage task alone may supply `following: {actor, gate, latch, refuge}` with matching role bindings. Following is enabled only while that specific attempt is active and its gate is latched, and ends with completion, reset or abandonment. Loader validation rejects following on any other task or as a placement state. The model has no general pathfinding, free-standing escort or authored attempt ID.

There is **no separate RF-12 evidence-limb field**. Authors bind the existing receiver terminal or plate. The simulation protects settled evidence by `(attempt ID, limb ID, holder object ID)` at regeneration start and completion; all limb, generation, weight and latch state survives refusal. Only exact `MarkEvidenceProposed` / `AckEvidenceSaved` acknowledgment releases it; failed and mismatched saves do not. Reset/abandon drop the binding with discarded unsaved evidence through the retained transition. Protection is transient and not persisted. This data contract does not alter that behavior or its presentation contract.

## Scenes, observations and typed presentation

ObservationSpec has `id`, `key` (equal to id), `section`, `title`, ordered `evidence`, ordered inspection `scenes`, `prerequisites`. A LevelScene has `id`, `trigger`, optional `observation` (safe replay-skipping owner), ordered `units`. Scene text is referenced by key, never embedded prose or asset naming conventions. The ending's scene is transient (no observation owner) and must trigger on its closing receipt being committed.

SceneTrigger always has `kind` and `section`. Additional fields are discriminated:

| kind | Relevant additional fields |
| --- | --- |
| section-entered | none |
| region-entered | `region` rectangle |
| interaction-completed | `object` |
| limb-removed | none |
| limb-replaced | none |
| receipt-committed | `receipt` task ID |
| observation-recorded | `observation` ID |

Irrelevant fields are invalid at the loader boundary. LevelSceneUnit has `id`, `kind`, `text`, optional `speaker`, `perceiver`, `evidence`. Kinds: `dialogue` (requires speaker), `document`, `evidence` (requires EvidenceID), `caption` (requires perceiver). Speakers/perceivers are uppercase CHR- identities, not localized names. Captions name Sol as the perceiver of subjective knocks; they do not establish a visible source or an objective cause. Evidence inspection is paused or safe outside hazard timing, understandable without sound, rereadable, and skippable only after its observation is committed. Dialogue units themselves are transient and not save transactions.

ObjectiveKey, RejectionKey and StateKey are distinct named string types based on PresentationID. Convert explicitly at catalogue/asset lookup boundaries. `keys.go` supplies objective, rejection and state vocabulary, including pending, failed, saved, protected, exposed, refuge, evidence-ready, waiting, following, departing, telegraph, active, recovery, defeated and sealed. Every nonempty semantic key used by content or session must resolve to an English entry; session-levels publishes these keys (and raw RejectionCode), not rules inferred from labels. The RF-12 key stays `TXT-REASON-REGEN-EVIDENCE`, raw code stays `regen_evidence_unsaved`, and English-catalogue must preserve exactly **Save the proof before regenerating.** Asset-binding owns explicit bindings and ResolveAsset; renderer-presentation consumes keys and loaded asset statuses without deciding rules from free text.

## Boss document fields and invariant policies

BossSpec fields: `schema_version`, `id`, `level`, `section`, `anchor`, `name`, `body` (`actor` or `equipment`), `target_object`, `victory_key`, `victory`, `prerequisites`, `health`, descending `thresholds` (two integers), `threshold_policy`, `transition_ms`, `target_lock`, `guard`, `attacks`, `relays`, `phases` (three records).

The required policies are `target_lock: telegraph-end`, `threshold_policy: interrupt-attack`, `guard: protected`, `victory: exact-save`. Health-threshold crossing interrupts the attack immediately and begins a transition. Targets are sampled once at telegraph end and remain locked through releases. Only exposed recovery permits damage. At zero health all combat stops with victory pending; failure or mismatched acknowledgment cannot publish it. Restoring the committed victory starts defeated. These policies are contracts for boss-engine, not optional permissive defaults. Loader validation must reject unknown policy values and phase/threshold counts even though standard array unmarshaling alone does not enforce JSON array lengths.

- BossAttackSpec: `id`, `behavior`, `target` (retained BossTargetKind), `marker` (text key), marked `bounds`, `telegraph_ms`, `active_ms`, `damage`, optional `projectile_speed`, `release_count`, optional `release_interval_ms`, optional `hazard`, `recovery`.
- Behaviors: `hook-sweep`, `thrown-weight`, `restraint-barrier`, `powered-sweep`, `floor-barrier`, `ranged`, `zone`.
- BossRecoverySpec: `duration_ms` (exposed opportunity), `exposure` (`protected` / `exposed`), `required_relays`. Live required relays block exposure; their defeat is not replaced by a distraction event.
- BossRelaySpec: `object`, `health`, `marker`, `actions` (`melee`, `projectile`, `thrown-limb`). Equipment housing and relay bindings use physical target roles (PADDLE, CAMERA or FUSE), not actors or service terminals; actor bosses bind ACTOR. There is no distraction action. Only declared physical actions can disable the relay.
- BossPhaseSpec: ordered `attacks` (attack IDs), `order` (`repeat` / `alternate`), optional `barrier` behavior, `required_relays`. Phase and recovery relay requirements both apply. Alternate cycles the learned pair, not a new minigame or deadline.

Rook binds an actor: hook sweep, thrown tally weight, then restraint barrier with a required relay and repeated learned attacks. The interlock binds powered equipment's maintenance housing, never Hale: powered sweep or marked floor barrier, ranged or zone attack with required relay, then alternation. Noncombatants remain outside arenas; refill/health preparation belongs in level sections. The later level authors own both boss JSON files; the examples in Go tests are representation fixtures, not shipped encounters or balance changes.

## Durable publication and verification boundaries

Acceptance, reset, abandonment, certification, boss victory, observations, checkpoints and closing are proposed snapshots. Publishing requires acknowledgment of that exact snapshot. Exit saves the next level/checkpoint and required observations together. Committed results survive restart without duplication; uncommitted work remains retryable. Identical repeated certification returns the same receipt; conflicting payloads fail. Acknowledged closing commits the single ending and seals further campaign mutation. Campaign/session/persistence follow-ups implement these operations on the retained prepare/commit/publish system; these data models do not implement storage.

The focused content tests cover inventory/order/ownership, evidence and checkpoint assignments, canonical minimum prerequisites, fresh registry storage, split prerequisite identities and failures, identifier coexistence, typed key encoding and JSON round trips for levels, scenes/triggers, placements, recovery, hazards and boss policies. They are ordinary Go tests discoverable by the project's fast check. The loader and validation tests cover strict discovery/decoding, local and canonical references, locale lookup, both modes, family evidence/bindings, Passage-only following, scene discriminants, recovery declarations and boss policies/prerequisites. Runtime encounters, RF-12 continuity and session routes require their own tests.

`internal/tbtd/contenttest` is importable test support, not shipped player content. `contenttest.FS()` exposes embedded repository-layout level/boss/English documents with all four service families and closing. `contenttest.Texts(ctx)` returns fresh map-backed `TextResolver` storage without depending on `LoadEnglish`; the shared and per-level documents use the agreed English document format. `contenttest.Complete(ctx)` builds an isolated synthetic ten-level inventory from those examples, including Vault's separate declaration and the sealed ending, for Complete validation and campaign tests. It is not an authored ten-level route or campaign-assembly qualification. No test here establishes a native/human playthrough, first-frame/body-rig/scale/UI acceptance, generated media, or independent literary/directorial approval.

Focused source verification uses `go build ./...`, `go vet ./internal/tbtd/content`, `go test ./internal/tbtd/content`, and formatting/lint on changed Go files. Retain actual results separately from this contract; a declared test is not evidence that it executed. See ../verification.md for the evidence and read-only manifest contracts.
