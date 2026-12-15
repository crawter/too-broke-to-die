# The Last Receipt — audiovisual direction

## Authority and handoff status

Direct the existing campaign in `screenplay.md`, in its order, with its binding dialogue and receipt text unchanged. The source is the supplied Revision 4 binding digest, not a directly read PDD. PR #50 was selected in the chat; the user accepted the brief. No replacement story or second campaign is authorized. `screenwriter.md` and `visual-director.md` in the project Library were consulted as supporting context; separate Screenwriter and Visual Director roles did not run.

This documentation delivers no generated or inspected images. Generation, pixel inspection, independent literary or directorial review, rendered readability and human visual approval remain unexecuted. The companion `asset-schedule.md` is preparation for later Generate Game Assets jobs, not finished artwork. Proxy artwork is not accepted final media.

## Visual system

- **Projection and camera:** flat, graphic industrial side-view noir. A side-view follow camera gives lead space in the direction of travel. Keep floor planes, route direction, relative scale and interaction reach legible through variable player positions and missing-limb states. Do not replace play with cinematic camera moves, filters or perspective shifts. Safe inspections can pause play or use a safe screen; release control back to the same route and state.
- **Value and palette:** four value bands. Cold blue-green and slate carry environments, amber identifies lamps, muted brass identifies hardware, off-white carries paper and readable text. Saturated orange-red is reserved for mandatory danger. Blood is small and dark, never a danger marker. No filters. Preserve character/terrain separation by value and silhouette as well as colour.
- **Geometry and material:** rectangular, repeated registry rooms contrast with irregular quay and loft construction. The clinic is pale and evenly lit, not a supernatural laboratory. Metal rails, wood decking, graft collars, lamps and paper establish material work rather than ornamental symbols. Avoid visual noise over routes, warning regions and text.
- **Reuse:** stairs and hall kits serve the gate, office and final lane; the final arena is equipment in that system, not a new environment or a giant Hale. Pumps reuse the pier's usable terrain vocabulary against the pumps backdrop. Exact dimensions are not established by the supplied digest: production must measure candidates and check runtime scale, not claim unprovided measurements.
- **Motion and state:** anticipation, locked target, active danger, recovery and pending-save stillness must read as separate states. Avoid incidental motion during dialogue or clues. Do not mirror asymmetric identities to turn them. Transformed props reuse files by translation, rotation, tint or code overlay; no extra image jobs are implied.

### Draw order

1. Backdrop.
2. Terrain.
3. Static props.
4. Interactive props.
5. Characters.
6. Loose limbs and projectiles.
7. Effects and warnings.
8. Runtime UI.

Independent motion and interaction stay on independent layers. A clue insert renders above a paused or safe screen, never as text baked into a backdrop. No concept image is a flattened substitute for these layers.

## Character anchors and performance

| Character | Invariants and required states |
| --- | --- |
| Sol | Short dark work coat, cropped dark hair, four open collars. Older brass is dull; regrown brass brighter by tint, not a magical glow. Preserve left and right sockets when she turns. Articulated core and parts cover all 16 socket masks, detached and thrown limbs, reattachment and ordinary action poses. Removal and regrowth are physical actions, not occult explanation. |
| Wren | Left sleeve pinned empty, never mirrored. Fixed adult poses; ledger held or left by action. Practical attention shifts between fee, book and people, not a biographical tableau. |
| Rook | Black oilskin and cap, pale left graft leg, dark right leg, separate hook. Articulated rig for all 16 socket masks. Keep her leg asymmetry at distance and on turns. After defeat she sits winded, hook out of reach, retaining the writ. Her dispatch refusal is an ordinary present action, not automatic redemption. |
| Ordinary bailiff | Articulated rig for all 16 socket masks. Telegraph, hit and distraction-immunity states use the shared readable markers; do not turn this actor into a third boss. |
| Hale | Ordinary man, dark coat, off-white cuffs, brass ring. Fixed poses behind an ordinary counter/desk. No monster silhouette, transformation or combat target. |
| Thessaly | Grey coat, cream apron, round spectacles. Fixed poses, asks and is refused; no diagram or effect that reveals a regeneration mechanism. |
| Ansel | Oversized coat and hearing horn; torso plus two legs, upright and incapacitated states. He follows only in the two accepted Passage attempts; other travel is authored arrival or off-screen departure. Do not use his reactions to confirm Sol's knocks. |
| Worker and clerk | Fixed practical work poses, not new speaking biographies. The shared worker can fill the pumps operator placement; the shared clerk can serve quay, gate, hall, vault and closing counters. No new operator image is required. |

Natural limbs are outside the debt-graft system. Show matching collar/socket affordances without implying that any limb or arbitrary block can close the hoist-office graft contact. A spare block may substitute on ordinary weight plates, not in that receiver.

## Shared interactive grammar

| State | Required visible treatment |
| --- | --- |
| Telegraph / active attack | Dashed outline / hatched region. A target locks once at telegraph end and does not chase during release. |
| Boss protected / exposed | Closed bracket / open bracket. Required relay is a square with a ring. A disabled relay needs an explicit changed overlay; distraction alone does not cut it. |
| Tide | Hatched lethal edge, rising staff marks pulsing before danger. Safe dry ledges and refuge remain distinguishable without colour. |
| Interact / refusal / refuge | Ring with hold arc / cross and short reason / dotted boundary. Keep interaction areas clear of dialogue boxes. |
| Trajectory | Dotted line and endpoint that differs by impact kind. Do not hide whether a limb will settle on the evidence holder. |
| Distraction immunity | Hollow hexagon or bar distinct from an active distraction. A hit and later immune state are different events. |
| Persistence | Accepted attempt, proof ready, pending save, failed save and saved receipt have separate static states. Do not animate a pending card as an accepted receipt or open a committed route early. |

At regeneration start and completion, RF-12 preserves held limb evidence until exact durable acknowledgment. Display `regen_evidence_unsaved` through `TXT-REASON-REGEN-EVIDENCE` as a cross with the text **Save the proof before regenerating.** Keep weight, latch, limb and generation unchanged on refusal. Ready, pending, failed and mismatched saves do not release protection. Keep the refusal visible while protected; clear it at exact acknowledgment. Normal reset/abandon are explicit attempt transitions, not visual shortcuts around proof. Preserve the no-missing-limbs refusal.

For both three-phase encounters, health thresholds interrupt attacks and enter transitions. Expose only during recovery and after required relay disablement. At zero health stop combat in a pending state; saved victory alone publishes defeat. Restored defeated bosses do not replay attacks. Place refill and health pickups before each arena, with noncombatants outside. Do not add a third encounter, global deadline or new minigame.

## Runtime interface and accessible reading

Draw in code: health; four socket states; five tally pips; selected socket and action; interaction prompt and progress; refusal reason; bottom two-to-three-line dialogue; evidence card; controls/settings/resume-or-restart/quit menu. All documents use one runtime receipt-card template: writ, settlement offer, chart, programme register, annex, log, declaration, receipts, work order and clock receipt. The clock card reports measured and stamped intervals, tolerance and result. The lock-plate insert is a clean physical plate image with its historical text rendered at runtime. Never generate legible document text into artwork.

Meaningful-sound captions are default-on. Clues and warnings never depend on sound or colour alone; audio-muted play must retain bells, attack warnings, failure and subjective-sound information. The knock caption explicitly names Sol as perceiver; a suitable shared caption is **Sol hears: one knock. [pause] Two knocks.** It does not name a source or say anyone else heard it. Use this same treatment at the pier and vault.

Support reduced flash, shake and motion without losing attack timing or flood warning information. Text and contrast must remain readable at the smallest supported window, with 1280x720 the minimum observed earlier, not a new measurement from this work. Reserve clean UI space at that size and test actual rendering later. Inspection is paused or safe, skippable on replay once recorded, and rereadable in a one-screen ordered evidence list. Failure and reset return to intelligible route and task states without implying a different story branch.

## Sound direction

No voiceover. Silence is preferred during dialogue and the knock. Keep meaningful cues above ambience and optional music without masking captions or introducing causal claims. Use original synthesized audio and the real licensed Noto Sans font in later production; this document does not supply either.

| Cue family | Source, perspective and use |
| --- | --- |
| amb-quay | Diegetic port bed at quay and pier; low enough to leave gaps for action feedback and speech reading. |
| amb-interior | Restrained diegetic room/mechanism bed for stairs, loft, registry, clinic and vault. Clinic stays even and ordinary. |
| amb-pumps | Diegetic pump cycle at drowned pumps; bells remain separately distinguishable. |
| music-bed | Optional nondiegetic bed; withdraw for dialogue and subjective knocks, never signal an unseen entity. |
| sfx-step | Metal and wood surfaces; silent in air. |
| sfx-motion | Jump, landing and evade feedback, without changing simulation timing. |
| sfx-limb | Physical detach, settle, reattach and regrow events; no supernatural explanatory motif. |
| sfx-hit | Ordinary impacts; lethal warning distinct from ordinary hit and environmental bed. |
| sfx-throw | Tally and limb release/impact feedback paired with trajectory and immunity markers. |
| sfx-gate | Gate/cart actions and distinct pump bells. The first pump bell is not the safe crossing signal. |
| sfx-service | Accept, progress and durable receipt feedback; distinct failed-save cue. Pending is not success. |
| sfx-knock | Subjective, dry one knock, pause, two knocks, identical at L4 and L9. No reverb implying an entity, no spatial source reveal, no other actor reaction. |

Mixer groups: master, music and SFX. Default-on captions cover every meaningful sound, including two distinguishable pump-bell events and the failed save. No clue is sound-only. Do not claim synthesized files, encoding, peak/loudness checks or font licensing inspection have run here.

## Scene staging in campaign order

The following stages the screenplay, not alternate dialogue. Keep its lines and consequences in `screenplay.md` authoritative. Backgrounds never disclose facts before the relevant safe inspection. Off-screen travel is ellipsis with a readable exit/arrival, not an implicit following mechanic.

## L1 — lantern-quay

- **L1-S1 Dock:** use the irregular quay silhouette and clear floor plane. Keep worker, crate and collar within one playable view. Draw the strap as a simple line, not a unique asset or a violent restraint scene. Hold the crate visibly while the player removes and reattaches the arm; no combat interrupts. Lead into the safe jump and drop-through, then the ordinary strike telegraph and evade, with dashed/hatched warnings ahead of the player.
- **L1-S2 Freight:** leave room behind the crate for pushing and clear space over the destination marker. Terminal ring/hold arc and pending state precede the saved receipt card. Quiet the port bed under the short exchange. The printed reference is UI text, not a backdrop spoiler.
- **L1-S3 Exit:** open the toll bar only on the saved receipt. Place Rook on the upper landing, visible but nonattacking. Give Sol's pocketing gesture time before returning camera lead to the exit. K1 and K2 remain safe to read.

## L2 — brass-stairs

- **L2-S1 Writ:** vertical stairs place Rook above Sol before she steps down. Her pale left leg becomes visible through action, not a cutaway that explains it. Separate the ordinary bailiff's telegraph lane from the writ reading. One-arm play stays legible; do not conceal reduced reach with a cinematic strike.
- **L2-S2 Deposit:** public hoist receiver, short gap and switch must be seen as a paid continuity-test route. Show collar contact seated in the cradle; a spare block is not accepted there. Work order and receipt name the hoist office, not the Concern. Show RF-12 refusal while proof is unsaved and the limb crumble only after exact acknowledgment permits it. Give Rook a visible pause on the new unmarked graft, with no explanatory glow or reveal.
- **L2-S3 Crossing:** signal released cart through switch/route state. A static cart is permitted if moving machinery is unsupported. Keep the timed crossing warning and landing readable with missing limbs; no invented moving-machinery system.

## L3 — tally-loft

- **L3-S1 Work:** irregular timber contrasts with repeated registry geometry. Put five-pip refill, guard, marked target and test terminal on a readable equipment route. A successful distraction must not look identical to the later immunity state. Stage Wren with the working ledger and separate dead list; fee exchange precedes the record discussion. No count carved into scenery as objective proof of cause.
- **L3-S2 Ansel:** make the offered slip visible in a safe pause, not during the guard's attack. Ordered evidence readout presents K5 before K6 while preserving the earlier Wren exchange. He offers a copied index, not an eyewitness reenactment.
- **L3-S3 Escape:** make guard at loft door, Wren's book and the cellar plate/latch simultaneously intelligible. A settled leg or spare block weighs the plate. Ansel exits off-screen through the cellar and is placed at the safe exit pause; do not animate general following or add an escort ticket. Preserve the latch action under player control.

## L4 — pier-nine

- **L4-S1 Old gate:** establish dry ledges, marked flood windows and Ansel's safe meeting position. The historical gate is permanently boarded and shut in every frame; its emergency-release housing is empty. Over the safe/paused screen, show a clean brass-plate insert with runtime clearance 02:13 and emergency-open 02:24 text. Ansel looks at the empty housing, not at a sound source. Lower the bed for the dry subjective knock once, pause, twice; caption Sol's perception and give Ansel no reaction. K7 is perception and K8 is the plate, not the same kind of evidence.
- **L4-S2 Grille:** round the corner, clearly separate the maintenance grille and plate from the boarded historical gate. Give the thrown detached leg a visible settle, then show the latch and active Passage/refuge boundary. Only now does bound Ansel follow. Safe flood windows, incapacitation/recovery and RF-12 refusal remain readable without audio. End with Ansel on the drier step; never open the old gate as reward.

## L5 — counting-house-gate

- **L5-S1 Offer:** reuse stairs/hall architecture and counter. Keep the paper offered toward Sol and returned unsigned in a safe exchange. Do not substitute a menu branch accepting the settlement. K9 is readable outside combat.
- **L5-S2 Rook:** put supplies before the arena and Ansel outside its boundary. Hook sweep uses an arc/lane telegraph; thrown weight locks the target at telegraph end; third-phase barrier and ringed square relay block exposure until disabled by a target action. Use brackets for protection and recovery, not leg colour. At zero health remove attack danger while pending; saved defeat leaves Rook winded, hook out of reach and writ retained. No execution pose, extra boss or surprise emergency batch.
- **L5-S3 Passage:** entry wait is distinct from following after acceptance. Use a spare block on the plate, separate refuge grille, marked short hazard and safe window. Only committed victory unlocks the ticket; only saved certification shows the Passage receipt. Stage Wren's offer of shelter at the safe endpoint. Finish Act I with Ansel safe and Sol's name publicly retained on the filing.

## L6 — suture-annex

- **L6-S1 Clinic:** pale, even light and ordinary furniture, no theatrical laboratory glow. Ansel's worsened breathing motivates care but does not start a new service or follower. Nurse help is authored; do not commission a new nurse image. Keep optional medical pickup separate from the short weight-plate records route; spare weight and graft are both valid plate loads.
- **L6-S2 Record:** use runtime chart and register cards in the safe alcove. Treatment date and batch reference are readable facts, not a montage proving regeneration's cause. Thessaly's request meets Sol's refusal in ordinary fixed poses. A service-route exit saves records and checkpoint without awarding a fabricated ticket.

## L7 — drowned-pumps

- **L7-S1 Flood cycle:** pumps backdrop and reused pier terrain, loose valve weight, marked destination and dry waiting landing. Keep Ansel and Wren on the landing by placement. Pair the operator line with distinct first and second bell captions; the first is pump operation, the second crossing timing. Staff marks and hatch preserve timing with audio muted. No combat.
- **L7-S2 Notice:** move attention from the machinery to Wren's notice and duplicate roll only in safety. Runtime text shows the reused clearance and Ilka's entry; do not add a portrait flashback of the dead. Return control to the final safe crossing. Later archive arrivals are authored ellipses, not a convoy following Sol through the flood.

## L8 — counting-house-hall

- **L8-S1 Ordinary office:** repeated rectangular counter bays. Let the double-pledge customer receive ordinary clerical service before Hale's summons moves Sol forward. Reuse fixed adult silhouettes for nonspeaking placements; no additional image job. Hale stays at human scale in dark coat, cuffs and ring. The unsigned settlement remains on the desk when she leaves; no confession or supernatural transformation.
- **L8-S2 Dispatch:** place Rook and guard beside the archive stair with two runtime papers to compare. A refused-dispatch state opens an ordinary witness route. Show no arena, victory card or new ticket. K14 and checkpoint acknowledge records and present refusal, not absolution.

## L9 — vault

- **L9-S1 Records:** repeated archive geometry with a short weight-plate/block traversal. Set the timer, marked target and reader in a coherent side-view action axis. Clock receipt displays measured/stamped intervals, tolerance and result; failure remains resettable and cannot masquerade as certification. The equipment test establishes timing only, not the lot's occupancy or the fire's cause.
- **L9-S2 Compare:** use one safe inspection screen for the three runtime documents; leave the originals in their tray when a duplicate is taken. Ansel arrives through the ordinary entrance; Wren stays at the outer counter. Thessaly's procedural-notice arrival is ordinary and causally prepared by the clerk's warning. The refusal to omit names and his departure do not become a confession. Save `o-vault-documents` only on completed inspection, carrying K15 and K16.
- **L9-S3 Declaration:** return the same dry knock pattern, caption and reduced ambience as L4; no flashback, gate motion, source image or Ansel reaction confirms it. Stay with the people as Ansel identifies his handwriting and Sol states the decision she always remembered. Give the sheet a visible handoff and a normal safe hold interaction to attach it; save `o-vault-declaration`, K17 and checkpoint before the final route. No fifth family or timed confession.

## L10 — closing-seal

- **L10-S1 Security lane:** reuse stairs/hall kit. Place Wren, Ansel and Rook at a safe door outside the equipment space; no following. Keep the custody lock and separate witness desk/public terminal visually distinct. Hale's refusal does not put his body in the boss rig. No global timer pressures reading or supply recovery.
- **L10-S2 Interlock:** maintenance housing is the exposed target on powered restraint equipment. Phase 1 teaches sweep or floor barrier; phase 2 adds existing ranged/zone attack and required relay; phase 3 alternates learned attacks. Telegraphs, locked targets, brackets, ringed square relay and recovery windows carry the fight without a new minigame. Stop the assembly at zero health; show pending then saved victory. Preserve the separate public terminal intact.
- **L10-S3 Counter:** short conversation, copies in clerk's custody, second set with Wren, Ansel confirming the roll and Rook witnessing the present filing. Hale registers without confessing. Keep a readable hold and pending state before the exact closing receipt is saved. End on a quiet wide screen with no explanation of the knock or regeneration and no epilogue. The committed ending rejects further mutation; the stayed transfer does not erase the prior clearance, cancel debts or establish liability.

## Disclosure and production invariants

Sol remembers her decision throughout. The knocks are Sol's subjective perception, never independent evidence. Regeneration is the only objective extraordinary event; its cause is unknown. The ignition cause was never established, and the inquiry has no ignition finding. No visual source, monster, flashback or acoustic effect may convert those limits into objective revelations. The historical gate remains shut in every frame, its release housing empty, and the maintenance grille separate. Clock certification supports only timestamps and the eleven-minute interval. The single ending stays the sale and retains the original clearance, debts and unresolved liability.

Later media acceptance must compare actual images and runtime presentation with these invariants and the full screenplay, not infer approval from this text or its automated tests. Development proxies must be explicit non-final code-drawn records with a persistent DEV PROXY ART label; release mode must reject proxies rather than call them accepted art.
