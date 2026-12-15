# The Last Receipt — audiovisual direction

## Authority and delivery

Stage screenplay.md in order, preserving its binding English dialogue and receipts verbatim. The supplied Revision 4 digest governs; the unavailable PDD at e194cd53ac8d was not read here. This records the existing direction, not a replacement story. Library screenwriter.md, visual-director.md and creative-common.md supply supporting craft context; game-art-production.md and asset-delivery-quality.md distinguish preparation from pixels. No separate Screenwriter or Visual Director roles ran here. This documentation delivers no generated or inspected images. Independent literary and directorial review, visual approval and runtime qualification remain unexecuted; documentation tests do not establish them.

## Visual grammar and continuity

Flat, graphic industrial side-view noir, four value bands: cold blue-green and slate surroundings, amber lamps, muted brass and off-white paper. Reserve saturated orange-red for mandatory danger. Blood is small and dark. No filters, bloom, grain or unexplained glow. Registry rooms use repeated rectangles; quay and loft use irregular working spaces; the clinic is pale and evenly lit. Material differences must survive downscaling rather than rely on fine texture.

Use a side-view follow camera with lead space. Maintain travel direction, floor plane, actor scale and exit orientation through connected sections. Keep interactable silhouettes apart from scenery and dialogue regions. Hold the camera steady for safe document inserts and return to the same orientation; do not hide an active hazard behind an insert. Evidence can be reread and skipped on replay once recorded. No forced cinematic action substitutes for the player's detach, throw, acceptance or final hold.

Draw order: backdrop, terrain, static props, interactive props, characters, loose limbs and projectiles, effects and warnings, runtime UI. Clean background plates contain no actors, removable props, transient warnings or localizable text. Markers and captions remain over effects. The clue insert is over a paused or safe screen, never baked into art. Paper, inscriptions, receipt contents and diagrams requiring exact text are runtime-drawn.

### Character invariants

- Sol: short dark work coat, cropped dark hair, four open collars. Older brass is dull; regrown brass is brighter by tint, not a new image. Keep left and right sockets correct on turns.
- Wren: left sleeve pinned empty; never mirrored. Her account book is work she protects, not a supernatural prop.
- Rook: black oilskin and cap, pale left graft leg, dark right leg, separate hook. The pale leg's meaning is not explained by an insert or flashback. After defeat she sits winded with hook out of reach, retaining the writ.
- Hale: ordinary man, dark coat, off-white cuffs, brass ring. Do not frame him as the final equipment target or give him extraordinary effects.
- Thessaly: grey coat, cream apron, round spectacles. His procedural arrival is not a confession or causal explanation of regeneration.
- Ansel: oversized coat and hearing horn; upright and incapacitated states. No reaction to Sol's subjective knock.
- Sol, Rook and the guard use articulated parts for all 16 socket masks. Ansel uses torso plus two legs and a down state. Other adults use fixed poses. Body scale and attachment alignment must be accepted in the first gameplay screen before dependent art.

### Prop invariants

The historical gate stays shut in every frame. The emergency-release housing is empty. The maintenance grille is visibly separate in position and silhouette; its opening cannot read as opening the old gate. Keep the receiver cradle, switch, plate and latch readable as different roles. The L2 cradle accepts a graft collar as temporary test load, not a sale altar. Interlock arms, relay and maintenance housing are equipment; the public filing terminal is separate and remains intact. Reuse a prop's file by translation, rotation, tint or overlay for transformed states; do not commission duplicate state paintings.

## Interactive presentation

| State | Required visible form and timing |
| --- | --- |
| Attack telegraph / active | Dashed outline before target lock; hatched region during active danger. Target locks once at telegraph end, never tracks after release. |
| Boss protected / exposed | Closed bracket / open bracket. Required relay: square with a ring, distinct from the damage target. Threshold cancels the attack into transition. |
| Lethal tide | Hatched edge and rising staff marks; pulse before danger. Show safe ledges and windows without relying on bell audio. |
| Interaction | Ring plus hold arc; keep object and player contact readable while the hold progresses. |
| Refusal | Cross plus short reason, never colour alone. RF-12: `Save the proof before regenerating.` |
| Evidence limb protected | Leave settled limb, holder weight and latch visible through pending and failed saves; no crumble or regeneration flourish before exact acknowledgment. |
| Refuge | Dotted boundary. Ansel's recovery and refuge action remain legible after an ordinary hit. |
| Trajectory | Dotted path and endpoint distinguished by impact kind; do not imply success before impact. |
| Distraction immunity | Hollow hexagon or bar after distraction; not colour alone. |
| Pending / failure / saved | Distinct static states, not an accepted receipt animation while saving. Failure remains actionable; saved appears only after exact acknowledgment. |

Session semantic keys drive presentation; renderer decisions never compare free text. Resolve assets through explicit (load group, typed state/object key) bindings, not name concatenation. Groups are shared or level-<level-id>. Missing or proxy records in development-proxy mode draw code proxies under a persistent DEV PROXY ART label; release fails closed. Proxy art is not final art or approval evidence.

UI is runtime-drawn: health, four socket states, five tally pips, selected socket/action, interact prompt/progress, refusal reason, bottom two-to-three-line dialogue, evidence card, seven-ticket ledger, and menu for controls, settings, resume or restart, and quit. All documents use one runtime receipt-card template: writ, offer, chart, register, annex, log, declaration, receipts, work order and clock receipt. No document image jobs. Allow the three archive documents on one safe inspection screen with clear reading order and retained originals/copy distinction.

## Sound and accessibility

English runtime text; no voiceover. Master, music and SFX mixer groups. Cue families: amb-quay, amb-interior, amb-pumps, optional music-bed, sfx-step (metal and wood; silent in air), sfx-motion, sfx-limb, sfx-hit (distinct lethal warning), sfx-throw, sfx-gate (cart and pump bells), sfx-service (distinct failed save), sfx-knock. Prefer silence during dialogue and the knock. Ambience must never mask mandatory feedback or imply an unseen agent.

The knock is Sol's perception, never independent evidence. Use one knock, pause, two knocks, dry, identical in L4 and L9; no reverb implying an entity and no visible source. Default-on meaningful-sound captions explicitly name Sol as perceiver, not an objective source behind the gate. Ansel does not react. Regeneration is the only objective extraordinary event; its cause is unknown. Sol remembers her decision throughout. The ignition cause was never established. No explanatory flashback, entity, causal treatment montage or epilogue.

All essential information works with audio muted. Bells have visible phase counterparts; tide, attack, immunity, refusal, pending and failure have shape/text equivalents. Clues never depend on audio or colour alone. Support reduced flash, shake and motion without removing timing information. Text and contrast must remain readable at the smallest supported window; 1280x720 is the earlier observed minimum, not a measured acceptance result here. Leave UI-safe negative space and allow reading outside hazard timing. Noto Sans is the intended licensed font; missing real font uses built-in fallback only in development-proxy mode with captions retained.

Audio production remains outstanding, with no assigned executor. Production command: `go run ./cmd/tbtdaudio generate -ffmpeg <path>` requires installed FFmpeg with libvorbis; do not substitute WAV for an Ogg stream or claim production without running it. Only the font handoff was offered by the person: `go run ./cmd/tbtdaudio fonts`, followed by read-only `go run ./cmd/tbtdaudio verify-fonts`. These are handoff commands for the separate generator, not commands executed or implemented by this documentation. No font, Ogg, WAV, licence notice or provenance file is delivered here. Separate generator READMEs own operational details.

## Directed sequence

Scene labels are authoring labels, not runtime IDs. Dialogue and receipt wording remain in screenplay.md; direction never changes the lines. The following stages all playable sections in chronological order.

### L1 — Lantern Quay (`lantern-quay`)

L1-S1 Dock: place worker and sealed crate on a safe flat floor with Sol's caught collar clearly separated against it. Draw the strap as a simple line, no combat during detach/reattach. Keep the full body in view so missing/returned arm is readable. After release lead into a low safe jump, drop-through ledge and isolated guard strike telegraph/evade, one lesson at a time. Metal/wood steps stop in air; limb/motion feedback has captioned equivalents.

L1-S2 Freight: quay backdrop and quay/drop-through terrain; Sol, worker, clerk, guard and distant Rook remain separate layers. Show the marked delivery zone and terminal together, then show a pending state until storage acknowledges the exact proposed snapshot. Show the safe receipt card only after that acknowledgment. Reduce quay ambience during the exchange. L1-S3 Exit: open only the toll bar on the saved receipt. Keep Rook on the upper landing, distant and non-attacking. Sol pockets the paper without a reaction cut inventing an answer. K1 then K2 remain readable before exit.

### L2 — Brass Stairs (`brass-stairs`)

L2-S1 Writ: reuse stairs and hall geometry, Rook above Sol before stepping down; preserve pale left/dark right leg asymmetry. Put writ text on the runtime card before ordinary guard pressure, not a new examination scene. L2-S2 Deposit: show cradle across a short gap, switch and cart release in one readable action axis. Show hoist-office work order and payer, not Concern branding that would change the commission. Settled graft/contact and save status remain visible; cross/refusal persists until exact save. Regrowth is unmarked apart from brass tint; Rook's question follows her observation. L2-S3 Crossing: reveal the released cart route with a marked safe window and cart cue; if machinery is static use switch/route state, not an invented moving-system promise. K3 precedes K4.

### L3 — Tally Loft (`tally-loft`)

L3-S1 Work: irregular loft beams leave target, refill chest and guard silhouette distinct. Show five tally pips, impact distraction then hollow immunity marker. Timed equipment feedback shows authored tolerance; fee dialogue takes a quiet safe pause. Wren keeps her ledger near her body; working expenses and clinic list are distinct. L3-S2 Ansel: settle the camera at the offered slip, not a flashback to a signature he did not witness. Keep K5 before K6 in the inspectable register even though Wren's ledger is present earlier. L3-S3 Escape: a guard reaches the door while Wren stays by her book; show cellar plate, settled leg or spare block and held latch. Let Ansel leave off-screen and place him at the safe exit pause. No follow indicator, escort task or invented pathfinding outside Passage.

### L4 — Pier Nine (`pier-nine`)

L4-S1 Old gate: pier backdrop, dry ledges and hatched flood edge frame a permanently boarded historical gate. Safe meeting point and inspection pause precede the separate crossing. Show the log plate insert with runtime 02:13/02:24 text; empty release housing stays in context. The dry subjective knock occurs once, pause, twice with Sol-named caption; no reaction from Ansel, moving gate or source reveal. K7 then K8 distinguish perception from independent inscription.

L4-S2 Grille: turn attention to the visibly separate maintenance grille and plate; do not pan as if the old gate opened. Dotted trajectory shows the detached leg's settled placement. Follow indicator appears only on active accepted Passage, after its latch conditions. Mark dry path, safe flood window, refuge and ordinary-hit recovery state. Save status/refusal remain distinct until acknowledgment. End quietly at the drier step with historical gate still shut.

### L5 — Counting House Gate (`counting-house-gate`)

L5-S1 Offer: repeated hall/stairs art, clerk's counter and readable offer outside danger. Sol returns the unsigned paper; no agreement effect or erased reference. K9 remains available before combat. L5-S2 Rook: show health/refill before arena and keep Ansel outside at Passage entry. Phase 1 hook sweep uses dashed warning then hatch and open-bracket recovery; phase 2 weight target locks before release; phase 3 barrier and ringed-square relay make required disabling distinct from distraction. Threshold transitions stop attacks. At zero health stop combat under pending save. Only saved victory gives winded seated Rook, hook out of reach, writ retained.

L5-S3 Passage: after committed victory reveal spare block, plate, separate refuge grille and short safe-window crossing. Only now activate bound following. Wren's quiet exchange occurs at refuge. Runtime receipt preserves Sol's public witness name and reference. Act I ends on safety, not reconciliation or an extra emergency encounter.

### L6 — Suture Annex (`suture-annex`)

L6-S1 Clinic: pale evenly lit ward backdrop with hall terrain. Stage Sol's request for help as practical concern; no combat flourish. Optional medical pickup and plate/spare-weight route to alcove are legible without requiring sacrifice of a graft. L6-S2 Record: safe chart/register inspection, K10 then K11. Hold on ordinary clinical work and Thessaly's refusal to give a better answer; no dose-to-regrowth montage, explanatory lighting or new supernatural clue. Sol refuses examination and exits the service route. Show saved checkpoint, not ticket receipt.

### L7 — Drowned Pumps (`drowned-pumps`)

L7-S1 Flood cycle: pump backdrop with reused pier terrain and valve-weight block. Put Ansel and Wren on a dry landing, not following. Distinguish first pump bell and second safe-window bell by visible staff marks/phase changes. Freight goal zone and terminal remain clear against moving water warnings. L7-S2 Notice: place sale notice and duplicate roll on safe runtime card; K12 then K13. Quiet Wren/Sol exchange before final safe crossing. No fight, forced escort or audio-only flood timing. Archive arrivals are authored ellipsis, not an unseen hazardous journey simulation.

### L8 — Counting House Hall (`counting-house-hall`)

L8-S1 Ordinary office: hall backdrop and repeated rectangular terrain, clerk/customer double pledge before summons. Use fixed adult poses and clerk/worker reuse rather than a new named character image. Hale sits within an ordinary office scale; settlement slides across the counter and remains there when Sol leaves. Preserve the admission and accession direction, not a confession. L8-S2 Dispatch: keep Rook, guard, current dispatch and original writ together beside the archive stair so comparison is perceptible. Runtime documents, not generated lettering. Her logged refusal opens the ordinary witness route. K14 and a saved replay-safe checkpoint; no ticket or second fight.

### L9 — Vault (`vault`)

L9-S1 Records: vault backdrop/hall terrain, short block-and-plate route, marked target and timestamp reader. Show measured/stamped interval, authored tolerance and pass/failure on runtime card. Reset remains available for failed/out-of-tolerance trials. Equipment certification supports eleven minutes, never clearance truth, signature, consent or ignition cause.

L9-S2 Compare: one safe inspection screen with three documents in order: received occupancy annex, signed clearance, emergency instruction/release log. K15 then K16; receipt stamp/Hale initials are text, not a causal fire reconstruction. Ansel and Wren arrive through ordinary entrance, Wren at outer counter. Thessaly arrives on procedural notice, asks omission, is refused and leaves without confession. No illustrative flashback invents events absent from the originals.

L9-S3 Declaration: return the identical dry subjective knock and Sol-named caption, never an objective sound source. Keep Ansel's handwriting admission and Sol's remembered decision in a steady safe view. Normal interaction attaches declaration K17; no minigame, fifth family or recovered-memory reveal. Show committed checkpoint before final route.

### L10 — Closing Seal (`closing-seal`)

L10-S1 Security lane: reuse hall/stairs art. Wren, Ansel and Rook wait at safe door, placed not following. Equipment blocks access to witness desk; Hale refuses release as an ordinary man. No global timer. L10-S2 Interlock: the combat target is powered restraint equipment, never Hale. Isolate powered arms, relay and exposed maintenance housing from the intact public terminal. Phase 1 sweep/floor barrier, phase 2 ranged/zone plus required relay, phase 3 alternating learned attacks; no new minigame or deadline. Use closed/open brackets, ringed relay and locked targets as learned. Health/refill before arena, noncombatants outside. At zero health stop assembly; pending is not saved defeat.

L10-S3 Counter: after committed victory stage clerk with originals/copies and declaration, Wren's second set, Ansel's confirmation, Rook witnessing present filing and Hale registering without confession. The player's closing hold and acknowledgment precede the final receipt. End on a quiet wide screen after Wren's offer and Sol's reply. Prior clearance retained; sale stayed pending inquiry; licence review referred. The dispute does not cancel debts or establish liability. The inquiry has no ignition finding. No explanation of the knock or regeneration and no epilogue. Committed ending rejects further mutation.

## Production boundary

Asset-schedule.md supplies dependency-ordered jobs, not inspected media. Dependent art requires the first gameplay screen and body rig to be approved; no such approval is claimed. Required runtime images are separately model-generated using actual accepted references, never sliced mockups or procedural proxies. Verify an available authorized OpenAI image model at production time; no model access or credential is asserted here. Generate Game Assets production and integration remain outstanding follow-up work. A later action on a base containing these documents uses screenplay, direction and schedule as preparation. Tests cannot inspect nonexistent pixels or perform independent literary/directorial review. Any verification not covered by an executed test remains unexecuted.
