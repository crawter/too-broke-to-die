# Level campaign transitions

The campaign package retains its `Snapshot` / `Prepare` contract. `content.NewLevelCampaign(ctx, set)` accepts a `LevelSet` checked with `Validate(mode, textResolver)`, repeats structural/reference validation, freezes an independent copy, and adapts tasks to the retained `CampaignDeed` contract. The constructor cannot resolve locale entries without the caller's text resolver; public `LevelSet.Validate` remains mandatory. It does not expand missing levels or synthesize emergency batches, closure deeds, narratives or player text. `campaign.New` accepts this manifest as well as the retained manifest during coexistence.

## Service evidence and prerequisites

Receipt IDs equal task IDs. The adapter splits typed prerequisites into `Deed.Prerequisites`, `Defeated`, `Observations` and `Checkpoints`, including the owning level's prerequisites. SUP, UTL, RES and PRV keep their service contracts; END is the authored closing task, not an ordinary service family.

For level tasks a `Certification` carries the evidence rule in `Evidence`, the authored receipt presentation key in `Trigger`, and the bound terminal in `Terminal`. `EvidenceObjects` contains every non-terminal role binding in authored binding order; those objects carry the task's `Object.Deed` ownership in the retained adapter. Terminals stay shared. The hold is at least 300 milliseconds (36 ticks at 120 Hz). A timed act additionally carries positive `MeasuredTicks`, checked against its authored stamped interval and tolerance. Simulation must establish the physical facts; a matching list of IDs alone does not prove that the world action occurred. No historical truth is certified by the clock test.

Only one ticket is active. Acceptance, reset and abandonment retain the existing attempt numbering. Certification clears the active attempt and creates one immutable receipt. Repeating its exact payload returns that receipt; any changed payload conflicts. Boss victories use `BossSpec.Prerequisites` and their own boss identities, independently of any closure deed. Route gates use typed prerequisites, and level order is advanced only by the authored exit, including levels with no ticket.

## Inspection, exit and restoration

`ObservationCandidate` names an observation and the exact ordered evidence and inspected scene IDs from its `ObservationSpec`. `Observe` prepares that durable fact. The caller is responsible for completing the safe inspection; dialogue and individual scene units are not persisted. An existing identical observation is replay-safe even after leaving its level; conflicting evidence or inspection payloads fail.

`LevelExitCandidate` names the exited level and supplies each of `LevelExit.Observations` in authored order, with its full inspection payload. `ExitLevel` atomically proposes those records, the authored checkpoint, destination level and destination anchor. It refuses an active ticket, unmet exit prerequisites, partial inspections or a conflicting payload. Already recorded observations and checkpoints are not duplicated. An incremental installation may save an authored destination whose registered level is not installed yet; its exact checkpoint anchor is retained, not replaced by an invented spawn.

`State.Progress` orders receipts, boss victories, observations and checkpoints. Snapshot validation replays this ledger, checking each fact against only its predecessors, and checks all saved bindings against the frozen content. It refuses duplicate facts, missing or reordered requirements, unsupported legacy state, forged checkpoint destinations and progress after closing. `Restore` also verifies an identified proposal's result digest before returning isolated state.

`RestorePlan` derives location, section, safe anchor, open route objects, mandatory actors and protected terminals from the level content. It includes committed receipts, observations, checkpoint history and boss victories. Accepted ticket identities and attempt numbers survive, but partial physical evidence, positions, projectiles, damage and other excursion state do not. The plan does not recreate following or transient evidence-limb protection. Simulation owns those lifecycles and the existing exact-save evidence acknowledgment contract.

## Proposal and publication boundary

Use `Prepare` with an immutable `Transition`, a campaign UUID and the next operation sequence. Exactly one level operation is accepted per request; an exit includes its own inspections atomically. A proposal is private: preparing it does not change the input snapshot, write storage, acknowledge storage, open a live gate or publish a receipt. Keep the committed snapshot until the store acknowledges that exact proposed snapshot. Failed, interrupted or mismatched saves must retain the committed input and retry the same request. The campaign package deliberately has no storage acknowledgment or publication method; session and persistence own those boundaries.

The latest identical request returns the existing snapshot. A changed payload under that sequence, a nonconsecutive sequence or a mismatched restored result digest conflicts. Direct helpers also return proposals, but durable callers use `Prepare` for operation identity. Queries such as `RequirementsMet` must receive the consumer's committed snapshot, never a pending proposal.

Certification of the authored closing task commits its receipt and `SealedEnding` together. Further mutating transitions are blocked. Exact request replay and identical receipt lookup remain read-only. `RestorePlan` and `ReplayEnding` expose the sealed ending by its typed identity without re-entering the retained ending sequence.

## Verification boundary

Focused display-free tests in the content and campaign packages cover the adapter's ownership and prerequisites, the four family attempt lifecycles, evidence validation and timing, private proposals and retry identities, atomic inspections/exits, checkpoint replay, boss order, post-victory Passage and sealed restoration. They use `contenttest`'s synthetic data, not an authored ten-level playthrough. These tests do not acknowledge real storage, drive a native session, qualify RF-12 simulation behavior, establish human visual approval or require a fresh committed asset manifest. Session, persistence and simulation tests must establish their own publication and world boundaries.
