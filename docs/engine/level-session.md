# Level sessions and publication

`session.NewWithLevels(ctx, owner, manifest, store, text)` constructs the level-bound path alongside `New` and `NewWithScenes`. Supply the concrete campaign owner, the frozen `content.NewLevelCampaign` manifest, the existing asynchronous `ProgressStore`, and `*content.Text` from `LoadEnglish`. The constructor revalidates installed levels in Incremental mode, level text ownership/speakers and the session's built-in semantic keys. It requires no retained narrative or ending identities. It does not open storage, start workers, acknowledge progress or select an asset mode.

The accepted Revision 4 digest and predecessor data/world contracts govern this implementation. The PDD itself is unavailable and was not read. This is an interface contract, not another creative plan.

## Frame and scene contract

The existing `HandleFrame`, focus/release policy, independent 120 Hz clocks, storage polling and immutable `FrameView` remain the adapter boundary. Continue/retry restores a level world into pause, with section-entry scenes queued for explicit resume. A transient death opens the retry screen without inventing a durable death record; retry rebuilds the last acknowledged checkpoint and active attempt.

Level scenes consume the simulation's section, region, completed-interaction, removed/replaced socket, committed-receipt and recorded-observation events. Events enqueue scenes in event order and authored order within an event. An observation's inspection scenes additionally wait for their authored predecessors and committed prerequisites. A scene plays once per transient restoration; recorded observation scenes are skipped automatically on replay. Unrecorded inspection scenes whose receipt/observation trigger is already committed are queued again when their section is restored, so an interrupted reading cannot strand an otherwise completed ticket. Dialogue, documents, evidence and captions retain their authored kind, speaker, evidence identity and perceiver. The session resolves their English text without inventing narrative wording or an objective cause for a perceived sound.

All scene inspection suspends gameplay, including hazard time. Advancing a unit does not write storage. `scene_advance` (or a fresh MenuConfirm press and release) advances one unit. `SkipLevelScene` skips transient dialogue/documents, but refuses to skip an observation until it is committed. `RereadObservation` opens a completed local inspection or any committed observation, including after reaching the sealed ending. Rereading does not create a second progress record or replay a terminal interaction.

## Actions

The exported `MenuAction` constants are available to display-free routes and native adapters:

- `EnterLevelSection`, target section ID: follow the physically reached authored link.
- Retained `accept_request`, `reset_request` and `abandon_request`: select the retained attempt transition after a terminal hold; reset/abandon retain confirmation.
- `CertifyRequest`: select certification from the completed terminal hold and physical evidence. A terminal hold pauses for this choice so reset and abandonment remain available even with ready, protected evidence.
- `RecordObservation`, target observation ID: propose only after every inspection scene has been completed in the current level (or return without writing if already recorded).
- `SaveCheckpoint`, target safe anchor: propose a physically reached checkpoint; repeating the acknowledged anchor writes nothing.
- `ExitLevel`: propose the physically ready authored exit; normal completed ticks also detect it. The session supplies the actual completed inspections, not caller-supplied evidence or destination identities.
- `RecoverLimbs`, `RecoveryReset` and `CompleteDeparture`: delegate to the declared simulation primitives. These do not enable general following or bypass proof protection.

Closing is not a service family. A completed closing-terminal hold first proposes its acceptance; its exact acknowledgment hands that same completed hold to a separate certification proposal using the retained campaign binding and hold duration. Gameplay stays frozen through both saves. If interrupted after acceptance, a fresh terminal hold retries certification on restart. Missing committed prerequisites publish a typed refusal, not a storage fault. Exact acknowledgment seals the campaign and queues the authored receipt-triggered ending scene. Finishing that scene opens the completed menu; restarting opens that menu from the sealed snapshot without replaying writes. Further mutation is rejected.

## One persistence boundary

Every durable action uses the retained `ProgressRequest`, prepared snapshot, operation identity, expected revision/digest, and `commitResult` validation. Pending and failed views contain only the acknowledged progress. Failure and mismatch retain the immutable request for the existing resolve/retry/discard protocol. Only the exact successful snapshot acknowledgment invokes the simulation's service/progress/boss acknowledgment and publishes the result.

An exit proposes all required observation payloads, the single checkpoint and the authored next-level anchor together. Observation-recorded exit scenes are presented after acknowledgment over the stopped source world, before installing the destination. Restart can go straight to that committed destination: these scenes are presentation, not another journal. An incremental missing destination leaves the exit saved and the old world paused/stopped, never substitutes another level or advances its simulation.

RF-12 retains its `(attempt, limb, holder)` identity and simulation guards. Certification records `MarkEvidenceProposed` with the pending request identity. Only after `commitResult` validates the exact snapshot and `AcknowledgeLevelService` succeeds does the session call `AckEvidenceSaved` with that same identity. Evidence-ready, pending, failed and mismatched saves leave protection intact. Attempt reset/abandonment discards the binding only through its exact acknowledged simulation transition. The raw refusal remains `regen_evidence_unsaved`; both the compatibility `RejectionID` and typed `RejectionKey` resolve `TXT-REASON-REGEN-EVIDENCE` to **Save the proof before regenerating.**

## Presentation handoff

The level path publishes `PlayerView.ObjectiveKey`, `PlayerView.RejectionKey` beside the raw `RejectionCode`, `PlayerView.StateKeys`, frame objective/state keys, and `WorldMarker.Key`. Every nonempty key must resolve to English; marker text uses its explicit `TextID`. Compatibility fields remain for the retained front end, but labels are not rule selectors on the level path. Progress includes acknowledged observations, checkpoints and the sealed ending; nested slices are copied at publication and on access. No asset ID is synthesized here. Asset-binding owns explicit asset records, and renderer-presentation owns drawing and the DEV PROXY ART label.

Boss execution remains the encounter executor's responsibility. The session consumes the retained `Boss` / `PrepareBoss` / `AcknowledgeBoss` / arena hooks; this contract does not substitute a mock victory or author the later encounter data.

## Verification boundary

`internal/tbtd/session/levels_test.go` uses predecessor `contenttest` data and the real campaign/world/session paths, with only the external progress store controlled. Tests cover transient units, captions, trigger order, safe inspection, reread/skip, private observations/checkpoints, atomic exit, failure/mismatch/resolve/retry, restoration, ordinary attempt transitions, RF-12 preservation and release, closing prerequisites and sealing, English key resolution and view isolation. They neither read nor regenerate the committed manifest, and they author no shipped later levels.

No build, vet, gofmt, lint or test command was executed by the writer: this environment has no command runner. The lane must run focused session checks and the retained simulation regressions. Source tests do not establish native playback, first-frame/body-rig/scale/UI approval, literary approval, human playthrough or final-media acceptance. Those remain unexecuted here. The committed manifest is intentionally untouched.
