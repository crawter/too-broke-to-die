# Morrowmolt

## Part A — Creative foundation and retained-system baseline

### A.1 — Scope, authority and production status

**Morrowmolt** is an original bodily action-adventure about a maintenance worker who can replace her limbs, but cannot replace the people her work leaves behind. Its promise is practical, painful ingenuity: put part of yourself where a whole person cannot safely stand; interrupt an apparatus that mistakes useful work for permission to continue; get somebody through a door before asking what the door records.

This document's creative choices are delegated authorial decisions, not claims of prior user approval. Its technical evidence is the supplied retained-system baseline from unmerged revision `bd6125fd2ea5`, not source inspected in this checkout. The checkout supplies no playable implementation. This is a **stageable screenplay**, not a loadable content pack or verified desktop playback. Authored-scene integration is incomplete in the supplied evidence. Dialogue, scene geography, request fixtures and authored consequences below specify intended content; they do not assert that a runtime already renders or persists them.

This installment contains the foundation and the complete playable prologue and first two locations. The remaining screenplay and full state/system mapping belong after this opening; visual direction, inventory, assignments and generation status follow the completed screenplay, in that order. No image, independent artistic review, runtime playback or pixel review is claimed here. No shell checks or test-backed structural inspections have been run. The external fast check's outcome must be reported from its actual execution, not inferred from this document. No Go module, code, tests or infrastructure are part of this creative deliverable.

Screenwriting and Visual Direction are not available as dedicated executable workflows in this run. The reviewed lane is the disclosed substitute. The writing applies **screenwriting.md**, **screenwriter.md**, **creative-common.md**, **narrative-engineering.md** and **editorial-quality.md**. Self-editing is not independent review. The substantive review requested for this opening concerns originality, dramatic causality, characterization, dialogue, continuity, stageability and fidelity to the baseline—not only headings and identifiers.

### A.2 — Capability labels and epistemic notation

- **EXISTING** means a behavior explicitly supplied in the baseline. Giving it new fictional meaning does not add a power. All player action clauses marked **EXISTING actions** in Part B refer only to the catalog in A.3. Unmarked literary business is authored presentation, not a new player verb.
- **PROPOSED** means a capability or content-model extension not established by that evidence. It is not delivered, and no required scene relies on it. No new gameplay mechanic is proposed for this opening.
- **Authored staging** means a choice of layout, dialogue, initial fixture, consequence or gate condition using retained content responsibilities. It is not evidence of a particular engine field, save API or completed integration. Health fixtures and rehearsal resets are specified explicitly below rather than passed off as a new healing/checkpoint mechanic.
- **Objective** describes an event that really occurs in this fiction. **Perception/testimony** names a character's sensory experience or claim. **Inference** is a conclusion evidence permits but does not establish. **Hidden author fact** binds continuity but must not be disclosed before its assigned revelation. Mechanical UI reports observed state, never an omniscient explanation of the world.

Instructions such as “hold,” “interact,” “throw” and “reset” refer to action names, not invented keyboard bindings. No fixed certification duration, boss health total, emergency deadline, walk speed or tick-to-second conversion is supplied where the baseline gives none. Critical prompts are readable text; a sound, color difference or voice performance must not be the only delivery route for a required clue or timing cue.

### A.3 — Retained capabilities and constraints

| Capability | Label | Binding limits and writing consequences |
| --- | --- | --- |
| Body and locomotion | EXISTING | Four sockets: left arm, right arm, left leg, right leg; exact keys appear only in the compatibility table below. Leg presence sets run, jump and evade capability. Arms are needed to carry and throw a loose limb. Do not invent exact missing-leg speed multipliers, a crawl attack, wall-climbing, remote limb control or locomotion for a severed limb. All required routes have ground access; no required exit relies on a limb count the task has asked the player to sacrifice. |
| Removal | EXISTING | A 350 ms channel, stationary on ground, costs 8 health and requires health strictly above 8. Pain, blood, capability-change and teeth-assisted arm-removal presentation events exist. The teeth event is presentation of removal, not a bite attack, gripping ability or exemption from the cost. Removal is not painless and is never involuntary player business in a cutscene. |
| Reattachment | EXISTING | A 400 ms channel. Retrieving and attaching a loose limb is distinct from regenerating. Interruptions must not be narrated as completed channels. |
| Regeneration | EXISTING | A 1500 ms hold restores all limbs and voids loose limbs. It does **not** establish health restoration, resurrection, duplication, healing another person or a permanent independent limb. A loose limb on a plate disappears if the player regenerates; a latched gate remains latched only when its latch objective has actually succeeded. |
| Loose-limb flight | EXISTING | Arm: 650 px/s, 25 damage. Leg: 600 px/s, 35 damage. One bounce; landing after 240 ticks. Trajectory preview up to 600 px. No repeated ricochet puzzle, aim beyond preview, explosive limb, tether or thrown civilian. A settled limb can weigh a pressure plate; a limb in flight is not yet settled evidence. |
| Nearby interaction | EXISTING | Within 48 px, a nearby civilian takes priority over a loose limb. Retrieval areas keep people and limbs separated by more than 48 px; when they overlap, the script tells the player why the civilian answered. It never promises a nonexistent target-selection wheel. |
| Renewable projectile | EXISTING | Capacity 5; refill by a 1.5 s hold at a marked station. Reporting stations create a waste incident. This fiction calls the material nightsoil, not ammunition conjured from light. Impact classes are receptor, source, boss exposed, boss protected, enemy, floor and blocked. An enemy hit distracts for 144 ticks; floor smears are temporary. No poison, permanent stain, remote detonation, additional capacity or specified projectile damage is implied. A smear is not lasting documentary proof. |
| Supply request | EXISTING | Push a sealed trolley to a pad; crusher hazard. No opening the trolley, carrying it, pulling it with a limb or assigning somebody else to push. |
| Rescue request | EXISTING | Weight a plate, latch a gate, have a named adult follow to a refuge. No invented civilian combat, child escort, crowd-control verb or teleport to refuge. |
| Utility request | EXISTING | Throw a limb into a paddle, then close a bypass switch. A wall switch is an interactable, not a promise of player-operated machinery outside this request. |
| Privacy request | EXISTING | Start a recorder, hit a camera. Recording precedes the hit. These are retained objective objects, not a general inventory recording/editing system. A recorder's evidence-ready result is not an upload acknowledgement. |
| Attempt and certification | EXISTING | Status vocabulary: available, blocked, active, evidence_ready, attempt_failed, pending, certified. Every successful service attempt ends in a certification-terminal hold. Evidence-ready is not certified; pending remains pending until storage acknowledges the receipt. A failed attempt needs reset. No fictional official's approval, animation or dialogue substitutes for the acknowledgement. |
| Boss | EXISTING | Dormant → telegraph → active → recovery, with transition between three health phases, then pending and defeated. Damage is accepted only during recovery. Protected hits are not secret progress. One later encounter uses protective relays A and B. Defeat remains pending until durably acknowledged; only then is the closure-terminal hold available. The script supplies no new attack input or arbitrary health values. |
| Campaign | EXISTING | Each batch has a shared emergency; gates exist; six ending stages are saved. No extra global real-time countdown, simulation of off-screen civilian deaths or free-form ending selector is established. |
| Authored model | EXISTING | Locations, encounters, objects, narratives, deeds, consequences, emergencies, endings, optional scenes, gates and presentation identities. Fixed slot patterns are preserved in the compatibility table. Their presence is not proof of a universal scripting language or new persistent fields. |

**Staging/retry contract.** These scenes are staged with both legs, at least one carrying arm, and health above 8 at the first required detachment; the prologue begins with all four limbs. This is an initial-condition requirement, not a claimed health number or refill behavior. A usable detached limb can be retrieved and reused across all six utility requests; a fresh detachment is not required for every request. Before entering a crusher lane, a refuge crossing or a boss attack, the player may retrieve, reattach or regenerate on the safe ground specified in the scene. The player may stop attempting any optional action. There is no reward for exhausting health.

If the player has health at or below 8, no usable loose limb and an unsatisfied limb objective, show **“Removal unavailable: health must be above 8. Reset this attempt or restart the encounter from its entry state.”** Do not invent healing from regeneration. The retained attempt reset clears failed objective progress; its health/limb restoration semantics are not provided. For stageability, an encounter restart means restaging its declared initial conditions, retaining only acknowledged campaign results. This is a rehearsal/retry requirement for the script, **not** a claim that a runtime checkpoint implementation exists. Automatic entry-snapshot restoration would be **PROPOSED** integration if the runtime lacks it; it is not required to perform these scenes with valid initial conditions and an explicit restage. A runtime build must settle that restoration boundary before claiming softlock-free play. An unavailable restart is not to be concealed by allowing a forbidden removal or silently minting health.

Failed attempts keep their failure text visible and offer the retained reset; merely returning to a pad is insufficient. Reset returns only the current unacknowledged request's fixtures to their authored start and does not erase certified work. Presentation must not label a reset “certified.” For an interrupted hold, show incomplete progress and permit another hold where the underlying attempt is still valid. Storage errors/delays leave **“Awaiting saved confirmation”** visible, with no invented timeout success or duplicate deed. An acknowledged deed's dialogue and count are applied once. If a process must be restarted while pending, reconcile the durable status before staging a success or another attempt. That is a content acceptance requirement, not a supplied storage protocol.

### A.4 — World, mythology and causal spine

**Place.** Orthe is a city inside a folded tidal sail. Its outer fabric gathers the brief warmth that reaches a salt plain. Wind shutters keep the heat in; drainage shutters keep living quarters dry. The same machine cannot maximize both. Kilns, trolleys, ration rooms and refuge passages are ordinary civic necessities. Work has physical value even when its paperwork is used cruelly.

**Fictional bodily premise.** A small class of maintenance workers carries a kiln-grown replacement body, called a *molt*. Iven Rill is one. A molt can regenerate its own missing parts under the retained rules. Its flesh hurts and bleeds; discarded parts are not separate people and cannot act. The process does not bring back other people or restore Iven's spent health. Ordinary residents cannot do it. Nightsoil is bodily waste collected at marked sanitation stations; throwing it is useful, undignified and sometimes reportable. Residents may recoil or joke, but the work is not an excuse to treat their bodies as disposable.

**Civic myth.** Children learn that the First Sleeper lent Morning two hands to mend the sky and was promised them back when the work was finished. A loose brass hand hangs on every shutter counterweight. Some workers touch it for luck. Officials teach that refusing an unfinished task would keep Morning asleep. Neither the brass hands nor belief in them causes a gate, a hit or regeneration. The myth supplies a language for obligation, not a secret magic solution.

**Chronological cause, including facts initially hidden from the player.** Years earlier, Iven and her partner Tern designed a segmented shutter system intended to vent one occupied district at a time. Under pressure to finish before a storm, Iven signed the tests for the inaccessible lower fabric using upper-floor measurements. Tern objected but helped install the system. The false completion record still lets the city divert dangerous water toward those lower dwellings. This morning the outer sail has stiffened with salt. Superintendent Vaska orders the lower fabric isolated to preserve heat for the rest of Orthe. Tern has voluntarily remained in the final diaphragm chamber to prevent the shutters closing on the evacuation route. He is not a captive brain, a machine voice or secretly dead. He cannot leave without another way to hold that route open. Vaska knows he is there and has allowed the isolation sequence to proceed.

Tern has sent a brief maintenance recording through the physical recorder chain. It reaches Iven at the outer intake. The recording is partial because a shutter damaged the recorder housing, not because a supernatural agency edits memories. Repeated taps on city machinery are ordinary pressure movement unless a person is visibly making them. The finale must not reveal every apparent noise as Tern speaking.

**Plot and external conflict.** Iven follows the route of Tern's marked splice through the city: the Marl Intake, the Hem House, the Counterweight Orchard, the Unfolding Engine. To open each onward gate she must complete work that makes passage genuinely safer, then confront the machine enforcing the district's isolation. Vaska wants usable heat and controllable evacuation; Tern wants the lower residents counted as people rather than excess load; Iven initially wants one person back and the signed lie left alone. Her actions save people while also making the certification chain legible. A completed request may be real good work and still be used to justify a bad closure. The player must see both, not receive a late claim that helping was secretly harmful.

**Inner arc.** Iven begins by treating her replaceable body as a private tool and Tern as her private business. The turning point is not discovering that pain is bad. It is recognizing that her signature has helped decide whose pain counts. She can no longer fix the shutter by keeping the same exclusions and volunteering a new limb. Tern need not forgive her because she reaches him.

**Experiential rhythm.** Practical bodily absurdity; a small rescue; difficult cooperation; the bodily cost of an apparatus; a quiet conversation where nobody asks for a performance of suffering. Iven's severed hand on a plate is both an effective physical solution and an image whose meaning changes as she encounters other people's work. Do not make every sentence a proverb about hands.

### A.5 — Cast and voice commitments

| Character | Independent intention, capacity and contradiction | Voice and binding limits |
| --- | --- | --- |
| **Iven Rill**, she/her, adult, playable moltworker | Wants Tern out before isolation; knows shutter maintenance; signed an unperformed test. She is patient with damaged tools, impatient with people who repeat themselves, and liable to offer her own body instead of answering a question. She remembers her signature from the start: no amnesia reveal. | Concrete, abbreviated under strain. Can say a plain apology. Never supplies technical knowledge the player has not been allowed to observe. Her pain is not a punch line delivered by the narrator. |
| **Tern Vale**, he/him, adult, shutter drafter and Iven's partner | Wants the lower route kept open even if Iven arrives first for him. Helped build the system; has not simply been right about everything. Likes growing beans in bent pipe and keeps failed seedlings. Physically alive in the last chamber. | Gives workable instructions, then corrects himself. Intimate shorthand differs from formal recording. Does not request a sacrifice as proof of love. |
| **Seli Marr**, she/her, adult, intake dispatcher | Wants six outgoing loads and six adults, including herself, accounted for before isolation. Knows the intake, not the whole city. Keeps a spoon warm inside a folded rag for her meal. Will interrupt a moving trolley to retrieve a person. | Lists nouns, checks names, dislikes vague promises. Humor is practical. Becomes an ally through observed work, not instant trust. |
| **Odo Fen**, he/him, adult, Hem House stitch foreman | Wants fabric workers admitted into the warm ring; fears a public discrepancy will invalidate their evacuation papers. He has trimmed the recorded occupancy under Vaska's instruction. Cares meticulously for the coat of his adult sister Bel. | Overpolite with authority, exact with cloth. His euphemisms fail when his sister is in danger. Not a comic coward who learns courage in one fight. |
| **Bel Fen**, she/her, adult, hem worker | Wants the people moving, with or without her brother's papers. Knows which workrooms were occupied, not why the isolation began. A competent evacuee, not a combat partner. | Short questions that require names or numbers. Refuses to speak for every resident. |
| **Vaska Dorn**, she/her, adult, sail superintendent | Wants the central heat reservoir preserved and the city governable. Understands the lower residents will be stranded, falsely frames this as an unavoidable machine decision. Protects staff who obey her and penalizes independent evidence. Accountable human antagonist, not a mind-controlled official. | Calm, complete sentences. Distinguishes what she ordered from what she thinks she can deny. Appears by posted messages/recordings in the opening; no live two-way communication is implied. |
| **Erri Sorn**, they/them, adult, orchard counterweight keeper | Reserved for the next location. Wants their exhausted crew relieved before the engine consumes the remaining movement allowance. Has the physical lower-test strip Iven did not complete. | Dry, specific about weights and elapsed work. Must show the strip, not diagnose Iven by intuition. |

Other named adults are introduced at their actual refuge crossings. A name on a request is not proof that its subject has arrived safely. Civilians never become temporary ammunition, limb donors or player-controlled companions beyond retained following behavior.

### A.6 — Campaign allocation and future continuity

**Design assumption:** location-slot progression follows the compatibility order in A.9. The baseline does not independently prove that order. Four location slots, five encounters each: four service-batch encounters followed by a boss encounter. Three prologue encounters precede them. There are twelve narrative slots and six saved ending stages; these are not twelve additional levels or six mutually exclusive campaigns.

**100 deeds / 16 batches.** Allocate six supply, six rescue, six utility and six privacy requests to each location: 24 service deeds per location, plus its boss-closure deed. Thus 4 × (24 + 1) = **100 authored deeds**. The four service families at each location are four batches of six requests: 4 × 4 = **16 batches**, with one shared emergency per batch. The four closure deeds are not extra batches. Prologue training does not add campaign deeds. This distribution is an authored design allocation within the supplied counts, not a claim that the unavailable branch's fixtures were reread. The complete authored route certifies all 100; there is no hidden 101st benevolence requirement. Optional inspection and conversation are not counted deeds.

A batch emergency is one condition shared across its six requests; it is not six individual timers. The emergency descriptions below give its visible cause, escalation and authored resolution. No off-screen death, numeric countdown or punishment for reading dialogue is attached. Failure is caused by the retained attempt's actual failure conditions, not an invented clock. The ongoing emergency continues narratively until all six receipts are acknowledged; local hazard loops remain legible while the player retries. Four batch completions permit a district's boss; acknowledged defeat permits its closure hold; acknowledged closure permits onward travel. These are intended authored gate predicates, not claims of a deployed gate implementation.

| Location | Dramatic work and irreversible knowledge | Forward consequence |
| --- | --- | --- |
| 1 — **Marl Intake** | Practical tutorial becomes a workday under isolation. Iven helps Seli move supplies and six adults, reads Tern's route mark and sees that a certified load is being presented as evidence that a corridor is empty. | Opens access to the Hem House. Seli can attest to whom Iven actually moved, not to Tern's fate. |
| 2 — **Hem House** | An occupied seam workshop is officially listed as empty. Odo's forged headcount and Iven's earlier false test become linked, without pretending they are the same act. A recorder preserves Bel's account before the camera is struck. | Tern's next instruction sends Iven to the Counterweight Orchard. Bel and Odo remain in refuge; they do not teleport into the next boss fight. |
| 3 — **Counterweight Orchard** | Erri shows the unperformed lower test. Iven must name her own participation while completing real relief work. The boss here owns the two protective relays. | Secures the passage/permit to the Unfolding Engine. Tern is confirmed alive here by a fresh physical trace before his eventual appearance. |
| 4 — **Unfolding Engine** | Iven reaches Tern. His staying was a decision, not a kidnapping; Vaska chose isolation over a more costly evacuation. Existing work and the last boss make an opening possible, not a new reality-bending sacrifice. | All closure receipts lead into the six saved ending stages. No regenerated limb substitutes for Tern's consent. |

**Ending foundation, to be dramatized in the continuation.** The six saved stages are a sequence, not six unexplained destinations: *Reckoning* establishes the actual work and testimony; *Terms* lets Iven and Tern agree what happens to the molt; *Stillness* confronts the cessation of the replacement cycle without treating temporary gameplay failure as canon death; *Underfold* shows the material place where discarded work accumulated, not proof of an imported afterlife; *First Open Morning* is a public reopening in which Vaska's accountability is not erased by a celebration; *A Place at Breakfast* is the lived tableau, conditioned on witnessed people and disclosed evidence. Ending presentation may use retained consequences and optional-scene variants. A branching body-choice implementation or additional ending tokens, if needed, is **PROPOSED**, not required to reach these six stages. The base dramatic outcome is Iven choosing to stop working after the evacuation, remaining present with Tern; the fate of a life after the final tableau is not a gameplay promise. Do not require a death button, resurrection ability or new moral-score system.

**Twelve narrative allocations:** three prologue transitions; two intake transitions; two Hem House transitions; two orchard transitions; two engine transitions; one ending coda. Brief request dialogue and persistent objective text belong to their encounters, not additional narrative slots. Long optional narrative scenes beyond those slots would be a **PROPOSED** content-model extension. They are not required here.

### A.7 — Scene and state conventions

A primary scene ID is defined once, in its Part B heading, in the form `SC-<PRO|L1|L2|L3|L4|END>-<nn>`. Repeated requests are numbered beats *inside* their encounter scene; they are not extra encounters or narrative slots. Later references use the same ID, not a second definition. Location scenes use numbers 01–05, with 05 the boss. The continuation uses the same pattern for the remaining locations and ending stages. Do not predefine their scene IDs here and then redefine them in their headings.

`state.<lower_snake>` is screenplay ledger notation, **not** a new runtime schema. Every variable introduced in this installment is defined below. Its storage/derived/ephemeral binding is completed in Part C. Counts are derived from acknowledged deeds, never incremented solely by a dialogue cue. References to request ordinals are prose, not new identifiers. Future states may be introduced only with a definition and an owning event.

| State variable | Initial value, meaning and writer/reader |
| --- | --- |
| `state.prologue_step` | 0–3; initially 0. Set on completion of each prologue encounter; opens the next. Staging progress, not an extra certification. |
| `state.current_attempt` | Initially available; one of the seven retained attempt statuses in A.3 for the selected service request. The attempt owns it; scene dialogue only reports it. |
| `state.marl_supply` | 0–6; initially 0. Number of acknowledged intake supply receipts; read by its batch exit and boss gate. |
| `state.marl_rescue` | 0–6; initially 0. Number of acknowledged intake rescue receipts; same ownership. |
| `state.marl_utility` | 0–6; initially 0. Number of acknowledged intake utility receipts; same ownership. |
| `state.marl_privacy` | 0–6; initially 0. Number of acknowledged intake privacy receipts; same ownership. |
| `state.hem_supply` | 0–6; initially 0. Number of acknowledged Hem House supply receipts. |
| `state.hem_rescue` | 0–6; initially 0. Number of acknowledged Hem House rescue receipts. |
| `state.hem_utility` | 0–6; initially 0. Number of acknowledged Hem House utility receipts. |
| `state.hem_privacy` | 0–6; initially 0. Number of acknowledged Hem House privacy receipts. |
| `state.batch_emergency` | Initially inactive; active while the current six-request batch remains incomplete, resolved at six acknowledged results. Projection of its one authored emergency, not a new global emergency or timer. |
| `state.boss_stage` | Initially dormant on entry to each boss; one of the seven boss stages in A.3. Owned by that encounter. |
| `state.marl_closed` | Initially false; true only after acknowledged intake boss defeat and the closure hold's acknowledged deed. Opens the next location. |
| `state.hem_closed` | Initially false; equivalent for the Hem House. |
| `state.waste_incident` | Initially false; becomes true on using a reporting station. Records that the incident occurred; does not count uses or impose a new penalty. Consequence presentation can acknowledge it later. |
| `state.splice_seen` | Initially false; true when the mandatory intake exit narrative presents Tern's marked splice. Optional early inspection uses the same fact, not an alternate clue requirement. |
| `state.headcount_heard` | Initially false; true after Bel's mandatory recorded testimony is presented and its privacy receipt acknowledged. It records a heard, saved account, not objective verification of every statement. |
| `state.signature_named` | Initially false; true when Iven acknowledges her signature at the Hem House exit. Later confession concerns the unperformed test, not a newly revealed secret memory. |
| `state.campaign_certifications` | Initially 0; derived acknowledged-deed total, bounded 0–100. At this installment's end it is 50. Prologue actions do not change it. |

Individual rescued people's acknowledged deeds are the evidence of arrival; no separate boolean per civilian is silently added. Inspecting optional props need not persist a flag. Gameplay health, limb occupancy, loose-limb position and projectile supply remain the retained simulation state, not duplicate screenplay variables. Mandatory transitions present their essential clue even when optional inspection was skipped.

### A.8 — Interaction and presentation contract for Part B

Each service scene contains six **fully authored requests**, played in listed order. They share their family's retained objective grammar, terminal rules and emergency, but have different practical subjects and dramatic turns. Each row supplies the objects, actual action and spoken/textual exchange. Nothing in a row's quoted response occurs until its stated trigger. Count advancement uses A.3 acknowledgement rules. The next request is blocked while the current one is pending; showing the next ordinal early is not permission to skip storage confirmation.

**Common supply beat:** start available request; push its sealed trolley through the crusher lane onto its marked pad; evidence_ready; hold certification; pending; acknowledgement → certified. The crusher's visible movement and marked swept lane are the hazard; do not add a random hit or invent trolley destruction physics. An attempt failure uses the retained failure event and a reset; player damage alone is not automatically an attempt failure unless the runtime reports one.

**Common rescue beat:** start; settle a loose limb on the marked plate; latch the opened gate; interact with the named adult, then lead them to the specified refuge; evidence_ready; certify/await acknowledgement. Latching must happen before retrieving/regenerating away the plate's weight. If the adult is stopped short, show **“Refuge not reached”** and continue the valid escort. On a reported attempt failure reset that crossing. The named adult waits safely in the entry fixture for a restage; the play does not canonize a death from a failed rehearsal.

**Common utility beat:** start; throw a limb into the marked paddle; use the bypass switch; evidence_ready; certify/await acknowledgement. Retrieve the same limb from its safe landing bay; a hit is not a permanently installed arm. A miss does not count as a hit; recover and try while active, or reset if attempt_failed. No permanent regeneration source is created by a spinning paddle.

**Common privacy beat:** start the recorder; then hit the specified camera with the retained renewable projectile; evidence_ready; certify/await acknowledgement. Recorders use authored lines, not arbitrary audio capture. A hit before recorder start does not complete the request. On attempt_failed, reset recorder and camera; during an otherwise active miss, refill and retry. Reports and floor smears are not evidence that a camera objective succeeded.

Each family has an on-site marked refill station on safe ground. Privacy scenes may require multiple refills because capacity is five and there are six requests. Reporting/nonreporting is disclosed before the hold. Stations have no healing effect. Boss safe bays have nonreporting refill stations and ground-level retrieval areas outside the attack lane; “safe bay” is authored geometry, not invulnerability. No NPC physically retrieves a limb or refills ammunition for Iven.

**Spatial continuity.** In each location the protected refuge walkway runs alongside the utility gallery and observation walkway to the boss barrier. Adults stay on that side after their acknowledged crossings. Their later lines are spoken within ordinary hearing of the adjacent recorder, not over an invented live intercom. Moving between these adjacent spaces does not return anybody to an unlatched danger lane. The Hem House gallery's test plate remains visible from the safe stair foot beyond the boss barrier. The counterweight route onward has a ground service ramp alongside the stairs; it does not introduce a compulsory climb with missing legs.

The opening does not add dialogue menus. Optional conversation is the existing nearby-civilian interaction and optional-scene presentation; choosing to hear it changes the player's lived exchange, not a hidden morality score. Meaningful mechanical choices include waiting or risking a crusher opening, using a precious removal or retrieving a loose limb, latching before regeneration, and refilling at a disclosed reporting station rather than walking back to a nonreporting one. A scene cannot tell the player they chose a sacrifice merely because they pressed its mandatory completion hold.

### A.9 — Compatibility mapping table: technical keys only

Legacy keys in this table are compatibility addresses, never creative names, displayed dialogue or diegetic labels. This provisional table establishes the opening's bindings and the complete allocation scheme; Part C will complete the mapping for every scene, state, consequence and ending. Ranges mean inclusive existing slots, not new wildcard identifiers. A request ordinal maps directly to the same numbered deed in its family.

| Invented content / responsibility | Retained compatibility address / constraint |
| --- | --- |
| Body socket order: left arm, right arm, left leg, right leg | `LIM-LA`, `LIM-RA`, `LIM-LL`, `LIM-RL` |
| Location order: Marl Intake; Hem House; Counterweight Orchard; Unfolding Engine | `LOC-HOS`; `LOC-CHU`; `LOC-MIN`; `LOC-INS` |
| Three prologue scenes, in order | `SC-PRO-01` → `ENC-PRO-01` / `ANC-PRO-01`; `SC-PRO-02` → `ENC-PRO-02` / `ANC-PRO-02`; `SC-PRO-03` → `ENC-PRO-03` / `ANC-PRO-03` |
| Five intake scenes, supply / rescue / utility / privacy / boss | `SC-L1-01` → `ENC-HOS-01` / `ANC-HOS-01`; `SC-L1-02` → `ENC-HOS-02` / `ANC-HOS-02`; `SC-L1-03` → `ENC-HOS-03` / `ANC-HOS-03`; `SC-L1-04` → `ENC-HOS-04` / `ANC-HOS-04`; `SC-L1-05` → `ENC-HOS-05` / `ANC-HOS-05`; onward exit `ANC-HOS-OUT` |
| Five Hem House scenes, same encounter responsibilities | `SC-L2-01` → `ENC-CHU-01` / `ANC-CHU-01`; `SC-L2-02` → `ENC-CHU-02` / `ANC-CHU-02`; `SC-L2-03` → `ENC-CHU-03` / `ANC-CHU-03`; `SC-L2-04` → `ENC-CHU-04` / `ANC-CHU-04`; `SC-L2-05` → `ENC-CHU-05` / `ANC-CHU-05`; onward exit `ANC-CHU-OUT` |
| Orchard reserved encounter / anchor slots, fifth boss | `ENC-MIN-01`–`ENC-MIN-05`; `ANC-MIN-01`–`ANC-MIN-05`; exit `ANC-MIN-OUT`; passage anchor `ANC-MIN-PERMIT` |
| Engine reserved encounter / anchor slots, fifth boss | `ENC-INS-01`–`ENC-INS-05`; `ANC-INS-01`–`ANC-INS-05`; exit `ANC-INS-OUT` |
| Six intake requests in each of four families, plus closure | `D-HOS-SUP-01`–`D-HOS-SUP-06`; `D-HOS-RES-01`–`D-HOS-RES-06`; `D-HOS-UTL-01`–`D-HOS-UTL-06`; `D-HOS-PRV-01`–`D-HOS-PRV-06`; `D-HOS-END` |
| Six Hem House requests in each family, plus closure | `D-CHU-SUP-01`–`D-CHU-SUP-06`; `D-CHU-RES-01`–`D-CHU-RES-06`; `D-CHU-UTL-01`–`D-CHU-UTL-06`; `D-CHU-PRV-01`–`D-CHU-PRV-06`; `D-CHU-END` |
| Six orchard requests in each family, plus closure, reserved | `D-MIN-SUP-01`–`D-MIN-SUP-06`; `D-MIN-RES-01`–`D-MIN-RES-06`; `D-MIN-UTL-01`–`D-MIN-UTL-06`; `D-MIN-PRV-01`–`D-MIN-PRV-06`; `D-MIN-END` |
| Six engine requests in each family, plus closure, reserved | `D-INS-SUP-01`–`D-INS-SUP-06`; `D-INS-RES-01`–`D-INS-RES-06`; `D-INS-UTL-01`–`D-INS-UTL-06`; `D-INS-PRV-01`–`D-INS-PRV-06`; `D-INS-END` |
| Intake emergencies: collapsing freight window / refuge shutter cycling / rising sump / unrecorded clearance | `EM-HOS-SUP`; `EM-HOS-RES`; `EM-HOS-UTL`; `EM-HOS-PRV` |
| Hem emergencies: trapping fabric press / seam-route closure / tension drain failure / false vacancy record | `EM-CHU-SUP`; `EM-CHU-RES`; `EM-CHU-UTL`; `EM-CHU-PRV` |
| Orchard and engine emergencies, four each, reserved | `EM-MIN-SUP`, `EM-MIN-RES`, `EM-MIN-UTL`, `EM-MIN-PRV`; `EM-INS-SUP`, `EM-INS-RES`, `EM-INS-UTL`, `EM-INS-PRV` |
| Prologue transitions: waking / instruction / departure | `NAR-01`; `NAR-02`; `NAR-03` |
| Intake: after six rescues / after closure | `NAR-04`; `NAR-05` |
| Hem House: after six rescues / after closure | `NAR-06`; `NAR-07` |
| Orchard two transitions / engine two / ending coda, reserved | `NAR-08`–`NAR-09`; `NAR-10`–`NAR-11`; `NAR-12` |
| Location entry gates, final threshold, orchard passage, stillness threshold | `G-HOS-IN`, `G-CHU-IN`, `G-MIN-IN`, `G-INS-IN`; `G-INS-FINAL`; `G-PERMIT`; `G-DEATH` |
| Six ending stages in dramatic order: Reckoning / Terms / Stillness / Underfold / First Open Morning / A Place at Breakfast | `END-REVIEW`; `END-CONSENT`; `END-DEATH`; `END-HELL`; `END-CEREMONY`; `END-TABLEAU` |
| Ending anchors for Stillness / Underfold / First Open Morning / A Place at Breakfast | `ANC-END-DEATH`; `ANC-END-HELL`; `ANC-END-CEREMONY`; `ANC-END-TABLEAU` |

Future presentation identities use uppercase hyphen tokens with an invented scope and a maximum of 160 characters. Allowed prefixes are ART, AN, FX, UI, MUS, AMB, SFX, STG, VOC, TXT, DLG, TUT, CAP and FONT. Part E owns their definitions; none is prematurely assigned here. Scene IDs are not asset IDs. Different location tokens, a seventh request in a family, more encounters, narrative slots or ending stages require a **PROPOSED content-model extension**, not a silent validator change.

## Part B — Playable screenplay

### B.1 — Performance grammar

Play in heading order. Each scene declares entry and exit; its inner request beats are not optional summaries. Spoken lines are binding text unless marked optional. Short exchanges can accompany play, but a mandatory clue is also available as readable text at its owning object/transition. Do not freeze a player in a crusher lane for dialogue. Transition narratives occur on safe ground after acknowledged results. “When” clauses protect player agency: no cutscene removes a limb, pushes a trolley, fires a projectile, signs a terminal or chooses to continue for the player.

All six request beats in a batch use A.8's full objective and A.3's failure/acknowledgement contract. Each beat adds specific action, text and consequence; its compact format is performance material, not permission to replace it with a generic generated request. Player-facing progress reads **“Confirmed n of 6”**, where n is acknowledged work only. Terminal text during submission is **“Evidence received locally. Awaiting saved confirmation.”** On acknowledgement: **“Saved confirmation received.”** A speaker can respond to a visible physical success before certification but cannot call it saved.

### SC-PRO-01 — A hand on the floor

**Place/time:** Outer intake changing recess, before the first shutter cycle of the working morning. **Present:** Iven; Seli at the recess opening. **Props/geography:** A coat hook on Iven's left, a brass hand hanging beneath it, a low training plate and gate ahead, dry ground between them. No active crusher or attacking enemy. **Entry:** `state.prologue_step = 0`; all limbs present; valid first-detachment health fixture from A.3. No campaign request is selected.

**Objective action.** Iven sits with her boots already on, trying to draw a sleeve over a brass repair staple. The sleeve catches. She does not automatically remove the arm. Seli, outside, slides a warm spoon into her rag and waits.

**SELI:** “Rill. Can you work?”

**IVEN:** “I can dress. Give me a moment.”

The player receives control before answering with an action. Text at the coat hook: **“Your body is a molt. Losing a limb changes what you can do. It still hurts.”** Inspecting the brass hand shows: **“Morning's loan. Please return after use.”** It is a civic tag, not a usable item.

**EXISTING actions.** The tutorial asks for one arm removal, on stationary ground. Prompt: **“Stand still on ground. Hold removal: 350 ms. Cost: 8 health. Requires health above 8.”** If the player instead removes a leg, the capability-change text identifies the actual affected locomotion and the next prompt offers reattachment/regeneration before proceeding; it does not pretend an arm was removed. If both arms are missing, the carry prompt stays unavailable until one is restored. Teeth-assisted removal uses its existing pain/blood event without a bonus attack.

When an arm lies on the floor, Iven flinches, then puts her intact hand against the coat hook. Seli looks away for the duration of the pain, not for the entire tutorial.

**SELI:** “Do you want the screen closed?”

**IVEN:** “No. Tell me when the lane clears.”

Text: **“A loose limb is an object. With an arm attached, carry it. A settled limb can hold a plate.”** The player carries and throws the loose limb onto the training plate. It must settle before the gate is credited as open. The required path through the gate stays on ground. A nearby latch bears **“Latch before collecting weight.”** The player uses it, then retrieves the limb and reattaches, or regenerates after the latch is secure. Prompt distinguishes **“Reattach: 400 ms”** from **“Regenerate: hold 1500 ms; all loose limbs disappear. Health is not restored.”** Regeneration before latching closes an unlatched gate; the text explains the missing weight, and the player can repeat or restage if removal is no longer affordable.

**Optional nearby interaction.** If Seli is within 48 px of a loose limb, she answers first: **SELI:** “You asked me. The arm is behind my boot.” She steps aside as authored civilian positioning, with no implication that the player can command arbitrary movement. The retrieval mark is outside her interaction radius.

**Exit/change.** After a successful plate/latch crossing with enough restored limbs for normal departure, set `state.prologue_step = 1`. The first transition presents Iven's empty coat sleeve being refilled by her own action, not an involuntary transformation. Seli opens no additional mechanical gate by dialogue.

**SELI:** “Tern sent something. Before you ask, I haven't heard it.”

**Failure/retry.** No certification here. Invalid removal is refused without cost. Incomplete channels remain incomplete. A missed plate permits retrieval; an unaffordable repeat uses A.3's explicit encounter restage, not a hidden heal. No tutorial action increments campaign deeds.

**Disclosure.** Objective: Iven's body sheds and restores a limb; Seli witnesses it. Perception: the flesh feels momentarily cold to Iven. Inference: none about death or immortality is warranted. Tern's recording has not yet played; Seli cannot describe its contents.

### SC-PRO-02 — The sanitation lesson

**Place/time:** Training drain immediately inside the outer intake, the same morning. **Present:** Iven and Seli. **Props/geography:** A nonreporting sanitation station marked **“LOCAL — no incident report”**; a reporting station marked **“LOGGED — refill creates waste incident”**; a practice receptor; a floor catch trench; a patrolling clearance machine behind a low divider. Both stations are on safe ground. **Entry:** `state.prologue_step = 1`. This is practice, not one of the sixteen campaign batches.

A drain lid rattles. Seli presses the edge with her boot until it sits flat.

**SELI:** “Fresh water isn't spare. Use the waste line.”

**IVEN:** “I remember the line.”

**SELI:** “Then remember which one writes your name down.”

**EXISTING actions.** Text: **“Nightsoil: carry up to 5. At a marked station, hold refill for 1.5 s.”** The player chooses a station. Completing the logged refill sets `state.waste_incident = true` and shows **“Waste incident recorded.”** This does not block the tutorial or add a fine. Seli responds once: **“It's a report, not a ban. Go on.”** The local station leaves that state unchanged. The game must disclose this distinction before the hold, not after a surprise penalty.

The player throws at the practice receptor. Prompt: **“Aim at the receptor, not the drain beside it.”** On a receptor impact the practice shutter moves. A source or blocked impact is identified as such and gives no receptor credit. A floor hit leaves a temporary smear: **“Floor impact. Temporary smear; receptor not hit.”** No line calls the stain permanent proof.

For the second practice action the player hits the clearance machine, then walks through its short patrol crossing during the existing distraction. Text: **“Enemy distracted: 144 ticks. Cross while it is occupied.”** If Iven waits too long, the machine resumes; hit it again after refilling if needed. There is no fabricated conversion into seconds. Its sweep is avoidable by waiting at the training divider; it does not have to be killed.

**SELI, on the first successful distraction:** “It can smell that with no nose. All that engineering.”

**IVEN:** “You sound proud.”

**SELI:** “I helped clean the first one.”

**Exit/change.** After receptor success and the completed patrol crossing, set `state.prologue_step = 2`. The instruction transition shows Seli pointing to the two station labels while the labels remain readable. Resources carry their actual remaining amount; no cinematic refill to five.

**Failure/retry.** Misses consume actual supply, not progress; either station remains reachable for a refill. An expired distraction is not failure. If the retained practice encounter reports failure, restage its fixtures; retain the truth of any acknowledged waste incident. No saved certification is fabricated. No irreversible choice depends on having ammunition remaining at exit.

**Disclosure.** Objective: projectile impacts and distraction occur. Seli's comment about smell is a joke, not a newly confirmed sensor specification. Waste reporting establishes a consequence system, not omniscient tracking of Iven's thoughts.

### SC-PRO-03 — The damaged message

**Place/time:** Intake dispatch shelf, moments later. **Present:** Iven and Seli. **Props:** A dented maintenance recorder, a route diagram behind glass, a sealed incoming trolley, a gate displaying a list of unfinished intake work. **Entry:** `state.prologue_step = 2`. Safe ground; no threat interrupts reading.

Seli sets the recorder on a flour sack, not in Iven's inventory. The player interacts to play it. Its cracked housing exposes a strip with Tern's habitual repair: two short stitches, one long. The strip is visible but the intake's matching physical splice is not yet known.

**TERN, recorded:** “Iven. I'm at the inner diaphragm. Don't take the warm stairs. They're closing the lower seam with people still—”

A scrape of torn housing; then a separate surviving segment:

**TERN, recorded:** “Follow my splice. Intake, hem, counterweights. Don't send a hand. Come yourself.”

The rest is damaged. Readable transcript supplies exactly these words and the interruption. There is no moving map beacon or promise of a live channel.

**IVEN:** “When did this arrive?”

**SELI:** “Before the freight shutter jammed. I can't give you a minute.”

**IVEN:** “I need the hem passage.”

**SELI:** “Then I need these out of it.”

She points at the sealed trolley, then the six adult names on the refuge list. Her finger stops on one smudged name. She rewrites it legibly.

**EXISTING actions.** The player inspects the gate's blocked work display and interacts with Seli to select the first available supply request. Text: **“Intake passage blocked. Supply, refuge, bypass and privacy work require saved confirmation; physical completion alone does not clear the gate.”** This is the first view of the four batch groups, not an order to certify unperformed work. The player can replay the recorder or read its transcript without spending a resource.

**IVEN, after the player elects to start the route:** “All right. First load.”

**Exit/change.** Set `state.prologue_step = 3`; expose the intake's first request as available and others according to the sequence below. Campaign certifications remain zero. The departure transition is Seli making space behind the trolley so Iven can choose to push it.

**Failure/retry.** No timed response or hidden deadline. Closing/reopening the message does not lose it. The blocked gate says what remains; hitting it does nothing. Do not begin the first crusher cycle with Iven trapped in unskippable dialogue. A restage resumes with the transcript still accessible.

**Disclosure.** Objective: this physical recording was delivered and damaged. Tern's location and warning are testimony recorded earlier, not proof of his present survival. Iven believes it is his voice; Seli can hear the same recording. Vaska's intent, the false test and the lower population total are not disclosed here.

### SC-L1-01 — What leaves on wheels

**Place/time:** Marl Intake freight aisle, first freight cycle. **Present:** Iven; Seli on the dispatch side. **Props/geography:** Six sealed trolleys in numbered alcoves; six correspondingly numbered pads beyond a ground-level crusher lane. A waiting recess interrupts the lane so no single crossing requires a jump. Certification terminal and nonreporting refill are behind the marked safe line. Containers show their contents on exterior manifests; Iven never opens them. **Entry:** prologue complete; `state.marl_supply = 0` on first visit. A restored visit begins with the first uncertified request, never a duplicated load.

The freight shutter strikes its own lower edge. Dust rises from the seam. Seli removes the spoon from her rag, sees the dust and folds it away again.

**SELI:** “Six loads. Wait for the press to lift. Don't wait underneath it.”

**EXISTING actions / shared emergency.** The emergency is a collapsing freight window: a cycling crusher threatens the outgoing lane while isolation narrows access. Activate `state.batch_emergency`; no numeric countdown. For **each** beat: start its request; push the specified sealed trolley, stop in the recess if needed, reach its pad, hold certification and await acknowledgement. A trolley on another pad is not credited. Count only the matching saved receipt in `state.marl_supply` and `state.campaign_certifications`.

| Beat | Playable action and binding exchange | Consequence after saved confirmation |
| --- | --- | --- |
| 1 — Broth | Display **“Push sealed broth trolley to pad 1.”** Iven pushes through the first open crusher interval. At the pad: **IVEN:** “This is heavy for broth.” **SELI:** “Bowls underneath. They expect people.” | Seli marks a physical line on her dispatch slate: **“Broth confirmed. Five loads remain.”** The refuge's meal supply is established without claiming anybody ate yet. |
| 2 — Dry wraps | Display **“Push sealed dry-wrap trolley to pad 2.”** A longer exposed approach makes the waiting recess relevant. **SELI, from safe ground:** “Not the salt-stiff ones. These have the blue cord.” Exterior text also reads **“DRY WRAPS.”** | **SELI:** “Good. They're dry now.” The condition is a hope she is trying to preserve, not a water-resistance mechanic. |
| 3 — Shutter pins | Display **“Push sealed pin trolley to pad 3.”** The pins audibly roll inside as the trolley moves. **IVEN:** “They'll use these to close the hem.” **SELI:** “And to brace the refuge. I can't split a sealed load.” | **SELI:** “Pins confirmed.” Both uses remain true; no player choice to open/divert the load is promised. Iven now knows useful supplies can also support isolation. |
| 4 — Drinking jars | Display **“Push sealed water trolley to pad 4.”** The lane's existing crusher movement continues. **IVEN, if the player waits in the recess:** “I'm waiting.” **SELI:** “I see that. Keep waiting.” | **SELI:** “Water confirmed. The jars made it.” No bonus for risking a hit; patient play is not shamed. |
| 5 — Bedding | Display **“Push sealed bedding trolley to pad 5.”** A corner partly hides the destination sign until Iven rounds it; a persistent objective names the pad. **SELI:** “Mind the paper. Bel needs that manifest.” | **SELI:** “Bedding confirmed. One more.” Bel's name is planted as a practical recipient, not a quest marker with unexplained significance. |
| 6 — Work coats | Display **“Push sealed coat trolley to pad 6.”** The last load passes the dispatch shelf where Seli's folded spoon waits. **IVEN:** “Is there one for you?” **SELI:** “I'll be indoors when the coats arrive.” | **SELI:** “Coats confirmed. That's what I told them, anyway.” At six receipts the freight emergency resolves; the rescue request board becomes available. |

**Failure/retry.** On a reported supply failure show **“Load not confirmed. Reset this attempt.”** Reset only that trolley/pad attempt; crusher movement remains a readable hazard. A hit is not an instruction to rewrite Seli's lines as if Iven died. If pending, show **“Do not move a second load: awaiting saved confirmation.”** No rescue work opens on the trolley's arrival alone.

**Exit/change.** Six acknowledgements resolve the batch emergency and lead to SC-L1-02 with `state.marl_supply = 6`. Seli walks to the refuge list in the adjoining safe area; there is no transition narrative slot spent here.

**Disclosure.** All manifests are objective exterior labels. Their eventual use is not yet witnessed. Seli's expectation of reaching indoors is a fallible plan, not narration that she will die. No camera angle or subtitle identifies the damaged recorder's sender as currently alive.

### SC-L1-02 — Six names, one shutter

**Place/time:** Intake refuge crosspass, immediately after freight confirmation. **Present:** Iven; the six adults to be escorted—Seli and five others—waiting in separated work niches. **Props/geography:** A cycling refuge shutter, one plate/latch crossing per request, sequential marked refuges on its protected side, dry retrieval bays farther than 48 px from waiting adults. The latches keep each completed crossing open; they do not stop all city shutters. **Entry:** six supply confirmations; begin first unacknowledged rescue request. Valid limb/health staging as A.3 if a fresh limb is needed.

Seli reads the list twice. Iven stops at the gate bar.

**SELI:** “That won't hold.”

**IVEN:** “I wasn't going to hold it.”

Seli puts the list somewhere Iven can read it without turning away from the crossing. If a detachment is needed, its marked standing area is outside the shutter lane; if the player already has a usable loose limb, the scene asks for no fresh removal.

**EXISTING actions / shared emergency.** The emergency is the refuge shutter cycling across an occupied transfer route. Set `state.batch_emergency` active. Each beat requires settled limb weight, latch, then nearby interaction with the named adult and an actual follow to the named refuge, followed by certification/acknowledgement. Retrieval before latching risks closure. Retrieve or regenerate only after checking latch success; regeneration does not revive a failed rescue. One recovered limb can serve multiple plates.

| Beat | Action, readable objective and performed dialogue | Acknowledged consequence |
| --- | --- | --- |
| 1 — Nemi Or, adult potter | **“Latch crossing 1. Lead Nemi Or to the Cup Refuge.”** Nemi keeps counting intact bowls on the broth trolley. **IVEN:** “Nemi. Follow me when the latch catches.” **NEMI:** “Does the broth go there too?” **IVEN:** “It's already over.” | Nemi sits where the manifest said the bowls would arrive. **SELI:** “Nemi Or, present.” A real supplied refuge connects the preceding work to a person. |
| 2 — Hadrin Pell, adult packer | **“Latch crossing 2. Lead Hadrin Pell to the Wrap Refuge.”** Hadrin starts toward a loose limb. Interact priority selects him if close: **HADRIN:** “Yours?” **IVEN:** “Yes. Leave it until you're through.” The player must actually latch before retrieving. | **HADRIN, inside:** “I'll tell them not to sweep it up.” **SELI:** “Hadrin Pell, present.” The joke neither removes pain nor gives Hadrin a retrieval ability. |
| 3 — Uma Reeve, adult riveter | **“Latch crossing 3. Lead Uma Reeve to the Pin Refuge.”** Uma refuses no hidden loyalty check; interaction starts following. **UMA:** “Did you send the pins?” **IVEN:** “Both sorts of door will get them.” **UMA:** “Then keep this one open first.” | **SELI:** “Uma Reeve, present.” The audience sees a refuge door braced with the delivered kind of pin as authored background action, not a new player construction verb. |
| 4 — Kes Tal, adult jar washer | **“Latch crossing 4. Lead Kes Tal to the Jar Refuge.”** Kes has a split apron tied at the knee. **KES:** “I can go faster.” **IVEN:** “You don't need to.” The route remains ground-level. | **KES:** “Good. I was lying.” **SELI:** “Kes Tal, present.” No unexplained injury/healing subquest follows. |
| 5 — Pera Doss, adult tally worker | **“Latch crossing 5. Lead Pera Doss to the Bedding Refuge.”** Pera reads the outward freight tally as they pass. **PERA:** “It says corridor cleared.” **IVEN:** “The loads are cleared.” **PERA:** “Same box.” | **SELI:** “Pera Doss, present.” Pera's observation becomes inspectable terminal text: **“Freight clearance: complete. Occupancy: not measured by this receipt.”** Do not silently change the receipt's real scope. |
| 6 — Seli Marr, adult dispatcher | **“Latch crossing 6. Lead Seli Marr to the Dispatch Refuge.”** She picks up the rag. **SELI:** “The list comes with me.” **IVEN:** “I wasn't going to take it.” **SELI:** “I know. That's why I'm saying it.” Iven leads; Seli's arrival must be observed before evidence_ready. | Seli reads her own name last: **“Seli Marr, present.”** She unfolds the spoon. The shutter emergency resolves at six saved receipts, not at this small gesture. |

**Transition narrative after all six acknowledgements.** On the protected side, Pera points at the freight display. A posted message from Vaska reads **“Cleared corridors may be isolated.”** Its scope is an official instruction, not a correct occupancy measurement. Seli lays the six-name refuge list beside it.

**SELI:** “That box is freight. Mine is people. Don't let them trade one for the other.”

**IVEN:** “Can I take the list?”

**SELI:** “No. Read it. Then go get your man.”

Iven reads the six names; readable transcript repeats them. She does not acquire a document inventory item. Seli can attest later because she holds the list.

**Failure/retry.** If an adult is not yet at refuge, the board says so; a prematurely held terminal produces no success. A reported failed crossing needs reset and restaging of that adult/plate/latch. Certified arrivals stay arrived. If civilian/limb proximity causes the wrong interaction, use the visible priority explanation and separated retrieval bay, not a target-wheel workaround. No optional death is inferred from a failed attempt.

**Exit/change.** `state.marl_rescue = 6`; emergency resolved; SC-L1-03 becomes available. The player learns what a freight receipt does and does not establish; no new investigative flag is needed to unlock utility work.

**Disclosure.** Objective: six adults reach named refuges and Vaska's posted instruction exists. Pera's fear that freight clearance will stand for absence is a supported inference; the next privacy work supplies a record, not proof of Vaska's private thinking. Seli knows only Tern's recording and the local incident.

### SC-L1-03 — The water under the floor

**Place/time:** Intake sump gallery, later in the same shutter cycle sequence; no real-time travel deadline. **Present:** Iven; Seli remains visible behind the refuge rail, outside retrieval range. **Props/geography:** Six paddle housings over shallow catch bays, six bypass switches on the ground path, adjacent certification terminal, nonreporting station. Throw distances stay inside the 600 px preview; housings accept the retained limb-hit behavior. Switches and landing bays can be reached without jumping. **Entry:** rescue batch acknowledged; first uncertified utility request active on selection.

Water comes through the grate in short pulses. A strip of cloth lifts, falls and lifts again. Iven watches two pulses before moving.

**SELI:** “Can you stop it?”

**IVEN:** “Here. Not where it comes from.”

**EXISTING actions / shared emergency.** The rising sump is one shared emergency. Its visible level/pulse is authored presentation, not a new drowning or fluid simulation. Each beat: throw a carried limb into its paddle, use its bypass switch, certify, await saved confirmation, recover the limb from the safe catch bay. Do not require a new removal after each hit. An arm or leg can supply the retained hit; different flight/damage values remain real and the script does not give legs arm velocity.

| Beat | Actual objective and dialogue | Result at acknowledged completion |
| --- | --- | --- |
| 1 — Bowl drain | **“Hit bowl-drain paddle; close bowl bypass.”** Iven tests the preview before throwing. On the physical hit: **IVEN:** “Caught.” On switch closure: **SELI:** “Not all of it.” | **“Bowl drain confirmed.”** That grate stops pulsing. Other grates continue; success is local, not a false promise of total drainage. |
| 2 — Wrap drain | **“Hit wrap-drain paddle; close wrap bypass.”** A detached limb settles in the bay under the housing. **SELI:** “Can you reach that?” **IVEN:** “There's a walk round.” The player uses it, not a telekinetic recall. | **“Wrap drain confirmed.”** Dry wraps remain above the stopped grate. Seli leaves space by the rail rather than walking into the bay. |
| 3 — Pin drain | **“Hit pin-drain paddle; close pin bypass.”** The switch has a pin-shaped label plus readable words. **IVEN:** “These labels used to face the worker.” **SELI:** “The inspector walks the other way.” | **“Pin drain confirmed.”** The inconvenient label remains a social detail; no new rotating-sign interaction. |
| 4 — Jar drain | **“Hit jar-drain paddle; close jar bypass.”** A clear preview line and a floor catch make a miss recoverable. On a miss Iven says only **“Short.”** On the eventual hit: **“There.”** | **“Jar drain confirmed.”** Do not play both success and miss lines on a single failed impact. |
| 5 — Bedding drain | **“Hit bedding-drain paddle; close bedding bypass.”** A stamped strip beside the switch bears the two-short, one-long splice. Optional inspect text: **“A maintenance repair matching Tern's recorder housing.”** **IVEN:** “He came through this gallery.” | **“Bedding drain confirmed.”** This supports passage through here sometime before the recording; it is not a live location update. Mandatory exit text will supply the clue if skipped. |
| 6 — Dispatch drain | **“Hit dispatch-drain paddle; close dispatch bypass.”** On closure the final pulsing strip lies flat. **SELI:** “My spoon was up there.” **IVEN:** “It still is.” | **“Dispatch drain confirmed.”** At six saved receipts resolve the sump emergency. All six drains are locally diverted; water has not ceased to exist elsewhere. |

**Failure/retry.** A paddle hit without switch closure remains incomplete. A bypass interaction without its required hit does not substitute. If Iven regenerates before recovery, the limb vanishes; the changed supply is shown, and A.3's valid removal/restage rules apply. A failed attempt resets only that request's paddle/switch evidence; no camera or civilian progress is affected. Reusing a limb is permitted; persisting six independent copies is not.

**Exit/change.** `state.marl_utility = 6`; emergency resolved; SC-L1-04 available. The splice is physically inspectable here and guaranteed at the exit narrative later. Iven can leave with the limb reattached or with whatever valid body/resource state the player actually chose; no automatic restoration shot.

**Disclosure.** Objective: the valves change local drainage. Iven's route inference is reasonable, not proof of when Tern passed. No noise from inside a housing is subtitled with Tern's name.

### SC-L1-04 — Keep the record, break the eye

**Place/time:** Intake observation arcade, after the sump work. **Present:** Iven; Seli at the protected dispatch shelf. **Props/geography:** Six recorder/camera pairs cover the six cleared work zones. A nonreporting refill is at the entry; a reporting refill is nearer the far pair and marked in words before use. Ground path connects both; no closed gate can strand the player without supply. **Entry:** six utility confirmations; first privacy request available.

A camera turns toward Seli's refuge list. She puts her hand over a name, then removes it. Covering one name would conceal her own evidence.

**SELI:** “Record first. I want it to show us here.”

**IVEN:** “Then why break it?”

**SELI:** “Because after the recording it still tells the shutter where we are.”

This is Seli's account of local clearance practice. The retained camera objective, not an invented general tracking simulation, determines the mechanical outcome.

**EXISTING actions / shared emergency.** An unrecorded clearance threatens to become the only official account. Shared emergency active. Start each recorder, hear/read its short record, hit its camera with a renewable projectile, certify and await acknowledgement. These are six distinct requests, not one recorder producing six awards. Camera hits consume actual capacity; at least one refill is needed if starting full and using one shot per camera. The more convenient reporting station sets `state.waste_incident` on use, with the disclosed report; the longer nonreporting route remains available.

| Beat | Recorded action / text, then required hit | After saved confirmation |
| --- | --- | --- |
| 1 — Freight eye | **“Start freight recorder. Hit freight camera.”** Recorder text: **SELI:** “Six sealed loads reached six pads. That is freight, not a headcount.” Iven fires only after recorder start. | **“Freight record confirmed.”** The camera is disabled for this objective; no claim that every city copy of the footage vanished. |
| 2 — Cup eye | **“Start Cup recorder. Hit Cup camera.”** **NEMI, recorded from refuge:** “Nemi Or. I am here. I want a bowl, if this thing takes requests.” | **“Cup record confirmed.”** Her joke gives her a reason to speak; the recorder cannot order food. |
| 3 — Pin eye | **“Start Pin recorder. Hit Pin camera.”** **UMA:** “Uma Reeve. The refuge door is braced. Nobody needs to close it on us to make it safe.” | **“Pin record confirmed.”** Bracing is witnessed locally; the line does not prove conditions in another district. |
| 4 — Bedding eye | **“Start Bedding recorder. Hit Bedding camera.”** **PERA:** “Pera Doss. There were people in the corridor after the freight tally cleared.” | **“Bedding record confirmed.”** The temporal discrepancy is explicit and legible without optional deduction. |
| 5 — Dispatch eye | **“Start dispatch recorder. Hit dispatch camera.”** **SELI:** “Seli Marr. Six adults in refuge. My list is here, not inside this machine.” | **“Dispatch record confirmed.”** The player cannot use this recorder to summon the physical list later. |
| 6 — Passage eye | **“Start passage recorder. Hit passage camera.”** **IVEN:** “Iven Rill. I'm going through the hem passage to the diaphragm.” A posted Vaska instruction reads **“All clearance must precede isolation.”** No reply comes. | **“Passage record confirmed.”** At six receipts the emergency resolves: there is now an acknowledged counter-record. It does not automatically persuade Vaska or stop the boss. |

If a shot hits an enemy, a floor or blocked geometry instead, show that actual impact class; it does not disable the camera. Seli does not compliment an unsuccessful shot. At the logged station's label she may say **“You can walk back. I'm not going anywhere.”** Taking the short route makes a real incident without a fabricated cost or lockout.

**Failure/retry.** Start-before-hit is binding. A premature camera strike cannot be edited into compliance; reset if the attempt reports failure. A miss while active permits refill and retry. No smear is photographed as an alternate solution. A pending request holds the next one blocked. Reset does not erase an already acknowledged record or undo a reported waste incident.

**Exit/change.** `state.marl_privacy = 6`; shared emergency resolves. All four intake counts are six, making the boss approach available. This is 24 acknowledged deeds, not a cleared location yet.

**Disclosure.** Recorders establish that named speakers made these statements in these places. The actual witnessed arrivals give independent support to their presence. No line certifies their opinion as a universal truth or reveals Vaska's private order. A physical camera being hit does not retroactively delete saved evidence.

### SC-L1-05 — The Grader's last load

**Place/time:** Intake weighing throat and hem exit, same working morning. **Present:** Iven; Seli and the other adults behind the latched refuge barrier, never in the boss attack lane. **Boss:** The Grader, a freight-clearance mechanism with an impact ram and an exposed service throat during recovery. **Props/geography:** Telegraph-marked ram lane; continuous ground route to two waiting bays; nonreporting refill and limb landing/retrieval area behind a solid divider. No required jump. Closure terminal beside the blocked onward gate. **Entry:** all four intake counts equal six; boss dormant. Only the first unreconciled boss result can be submitted.

A freight display reads **“ALL LOADS CLEARED.”** Under it, the Grader's shutter begins to lower across the passage Iven needs. Seli calls from refuge, not from inside the lane.

**SELI:** “It doesn't know there's another kind of load.”

**IVEN:** “I know where it rests.”

**EXISTING actions / combat score.** Player entry to the approach activates the retained boss cycle. No cutscene throws the first limb. Use the renewable projectile against the exposed throat in recovery, or use a carried limb with its actual damage and cost/retrieval tradeoffs. Projectile damage and boss health numbers are deliberately not invented: accepted exposed hits advance the retained encounter; health-phase transitions come from its actual state. Protected hits show **“Protected — wait for recovery”** with no damage credit. If exposed projectile hits are unsupported by a particular integration, that integration must use the retained limb damage path rather than invent projectile damage; the script remains performable with a valid limb fixture.

1. **Dormant → telegraph, phase one.** The ram raises; its swept strip is marked in words and geometry. Text: **“Ram preparing. Leave the marked lane.”** Iven can walk into a waiting bay. The warning is not an invitation to spend a missing evade capability.
2. **Active → recovery.** The ram crosses only its established attack lane; during recovery its service throat opens. Text changes to **“Recovery — exposed throat.”** Player fires/throws; an exposed hit produces the correct impact class. After a missed window, another cycle occurs. No damage is granted for merely surviving.
3. **Transition to phase two.** The freight display physically steps from **“SORT”** to **“COMPRESS.”** The same retained stages repeat; do not invent a new grab or a hidden floor collapse. If a thrown limb is still in the landing bay, **SELI:** “You left that.” **IVEN:** “After the ram.” Omit this exchange if no limb was thrown or it has already been recovered. Retrieval waits until the lane is safe.
4. **Transition to phase three.** Display: **“ISOLATE.”** The shutter moves against its stop as authored pressure presentation, not an extra lethal timer. Repeated telegraph/active/recovery windows remain the only damage opportunities. Iven speaks no automatic boast. The player determines the last valid hit.
5. **Pending.** When combat reports its terminal result, text: **“Grader stopped. Awaiting saved defeat.”** The throat goes still, but the gate stays blocked; no closure hold appears as successful yet. Seli says **“It's stopped,”** not **“You're cleared.”**
6. **Defeated.** Only durable acknowledgement changes `state.boss_stage` to defeated. Text: **“Defeat saved. Hold closure terminal.”** The player performs the closure hold. Its receipt must also be acknowledged before `state.marl_closed = true`; it is the intake's 25th deed and the campaign's 25th certification.

**Failure/retry.** Requested combat failure restages the boss entry with prior 24 receipts intact, no invented canon death or loss of rescued adults. A missed throw can be recovered on safe ground; an empty projectile supply can be replenished. A low-health limb dead end uses A.3's declared restage, never free healing. Unexpected shutdown while pending reconciles the durable result before repeating the fight or awarding closure. The closure terminal cannot be used to skip an unacknowledged defeat.

**Mandatory exit narrative.** On safe ground beyond the acknowledged gate, Iven finds the same two-short, one-long repair in the hem passage seam. Readable text: **“Tern's splice continues into the Hem House.”** Set `state.splice_seen = true`, whether or not the sump strip was inspected.

A scratched maintenance note is trapped under the splice: **“Don't close what you haven't walked.”** It is in Tern's familiar block hand, but unsigned; UI says **“A note beside Tern's splice,”** not **“Proof Tern is alive.”**

**SELI:** “If he comes back first?”

**IVEN:** “Tell him I took the slow way.”

**SELI:** “He'll know.”

Iven can inspect the note and return to the refuge rail before leaving. Seli is eating broth with her warmed spoon. She offers no magic restorative meal; the encounter makes no health change for looking at food.

**Exit/change and disclosure.** Onward gate opens to SC-L2-01 only after closure acknowledgement. Objective: the Grader is stopped, the route physically opens, the marked seam continues inward. Iven infers Tern used this path; the note's age is unknown. The saved receipts measure completed work, not moral innocence. No ending is reached and no lower-district population figure has been established.

### SC-L2-01 — Coats before people

**Place/time:** Hem House receiving hall, later that morning. **Present:** Iven; Odo Fen behind the manifest rail; Bel intermittently visible through the seam-room grille. **Props/geography:** Six sealed supply trolleys face a ground-level fabric press lane with waiting recesses. Six pads serve evacuation stores. Safe terminal and nonreporting refill at the entry. An occupancy board reads **“WORKROOMS VACANT.”** Bel is plainly at work behind it. **Entry:** `state.marl_closed = true`; valid body/resource staging contract; first Hem supply request available. Prior certified work persists.

Odo brushes a loose thread from Bel's coat sleeve, lays the coat flat on his side of the grille and pushes the manifest toward Iven without looking up.

**ODO:** “You can go through when the transfer's complete.”

**IVEN:** “There's someone behind your vacancy board.”

**ODO:** “It's a room designation.”

**BEL, through the grille:** “It's my room.”

**EXISTING actions / shared emergency.** The fabric press is cycling across the outgoing supply lane while the seam route prepares for isolation. One batch emergency active. Each request is the full push/pad/certify/acknowledge sequence; trolleys stay sealed. The vacancy discrepancy is visible on entry and cannot be missed because the player skipped optional lore.

| Beat | Player action and binding exchange | After saved confirmation |
| --- | --- | --- |
| 1 — Drinking water | **“Push sealed water trolley to pad 1.”** At the safe recess Odo calls **“The seals mustn't touch the press.”** **IVEN:** “Neither should I.” | **ODO:** “Water confirmed.” He checks the seal and then asks **“Did it catch your sleeve?”** His care is real but does not undo the false board. |
| 2 — Boot soles | **“Push sealed sole trolley to pad 2.”** **BEL:** “If those are for the warm ring, send our sizes with them.” **ODO:** “They have the forms.” | **BEL:** “They have the wrong forms.” **“Soles confirmed.”** No inventory system for selecting sizes is introduced. |
| 3 — Meal tins | **“Push sealed meal trolley to pad 3.”** Iven hears one tin knock inside. **IVEN:** “How many here?” **ODO:** “On shift or registered?” | **“Meals confirmed.”** Odo's distinction delays an answer; the script does not let UI turn it into a true zero. |
| 4 — Lamp wicks | **“Push sealed wick trolley to pad 4.”** A press interval gives a choice to wait in the recess. **BEL:** “Stay there. It catches late.” Her warning concerns the visible hazard, not a hidden timing rule. | **ODO:** “Wicks confirmed.” Bel has helped the person she is about to ask to help others. |
| 5 — Dry blankets | **“Push sealed blanket trolley to pad 5.”** **IVEN:** “These came through the intake.” **ODO:** “Then Marr stayed.” **IVEN:** “Marr reached refuge.” | **“Blankets confirmed.”** Odo learns Seli's actual arrival, not her opinion of him. He cannot repeat the private refuge conversation. |
| 6 — Finished coats | **“Push sealed coat trolley to pad 6.”** Bel points through the grille to her own coat beside Odo. **BEL:** “Mine too. If they're going where we go.” The player pushes, not opens or exchanges the coat load. | **“Coats confirmed.”** At six acknowledgements resolve the press-transfer emergency. Odo leaves Bel's coat on the rail and unlocks no gate by spoken permission; the rescue batch becomes available through its authored predicate. |

**Failure/retry.** The press is the retained crusher hazard, not a new cloth-entanglement mechanic. On actual attempt_failed show **“Transfer failed. Reset this load.”** Keep prior saved loads. Wrong pad and pending behave as at the intake. If the player waits to listen, the safe recess remains safe; no reading-time penalty.

**Exit/change.** `state.hem_supply = 6`; emergency resolved; SC-L2-02 available. Odo's manifest says goods delivered. It cannot count as evacuation. Bel's room remains visibly occupied until her own crossing.

**Disclosure.** Objective: the vacancy label conflicts with visible people at work. Odo's “designation” is an evasion, not narration. The player has not yet heard who ordered the false count; do not include Vaska's signature in a background close-up as an accidental early revelation.

### SC-L2-02 — The names behind zero

**Place/time:** Hem House seam-route crosspass, immediately after supplies. **Present:** Iven, Odo, six named adult workers including Bel. Odo stays on the refuge side of the manifest rail; he is not an uncounted seventh rescue deed. **Props/geography:** Six plate/latch crossings feeding sequential refuge bays; all on a ground route. The vacancy board is visible from the final bay. Retrieval marks lie outside civilian interaction radii. **Entry:** six supply confirmations. Select first uncertified rescue request. No workroom occupant is counted as rescued by the supply tally.

Odo takes a blank sheet and writes a large zero. Bel turns it over. He starts to turn it back; she holds the edge until he lets go.

**BEL:** “Write the names on this side.”

**ODO:** “It isn't the local copy they use.”

**BEL:** “Use it here, then.”

**EXISTING actions / shared emergency.** Seam-route closure is one shared emergency. For each adult, settle weight, latch gate, start following, reach the specified refuge, certify and await saved confirmation. One reused loose limb suffices when retrieved correctly; latching is not optional. Existing follow behavior determines arrival; a line spoken from the far side cannot fake it.

| Beat | Objective and performed exchange | Saved consequence |
| --- | --- | --- |
| 1 — Dema Soot, adult cutter | **“Latch crossing 1. Lead Dema Soot to the Water Refuge.”** **DEMA:** “There's a knife left on my bench.” **IVEN:** “It can stay there.” **DEMA:** “Good. I was asking permission.” | **ODO, writing:** “Dema Soot.” She drinks from the delivered stores in authored background business; no healing effect for Iven. |
| 2 — Rusk En, adult bobbin carrier | **“Latch crossing 2. Lead Rusk En to the Sole Refuge.”** Rusk turns sideways though the passage is wide. **IVEN:** “You fit.” **RUSK:** “Without the rack. I keep forgetting.” | **ODO:** “Rusk En.” A carrying habit gives the body specificity; it is not a new encumbrance puzzle. |
| 3 — Tavi Loam, adult mender | **“Latch crossing 3. Lead Tavi Loam to the Meal Refuge.”** **TAVI:** “He said this was precautionary.” **IVEN:** “Come through first.” **TAVI:** “I am coming.” | **ODO:** “Tavi Loam.” Tavi's irritation survives the rescue; gratitude is not mandatory payment. |
| 4 — Enna Voss, adult lamp tender | **“Latch crossing 4. Lead Enna Voss to the Wick Refuge.”** **ENNA:** “Is the intake open?” **IVEN:** “The refuge is. I stopped its Grader.” **ENNA:** “That's not what I asked.” | **ODO:** “Enna Voss.” Iven has told the truth within its scope. Do not open a backwards city-wide escape route on the strength of this conversation. |
| 5 — Jori Fennel, adult washer | **“Latch crossing 5. Lead Jori Fennel to the Blanket Refuge.”** **JORI:** “Wait. The latch hasn't seated.” If the player already latched, use **“The latch is seated. Go?”** Iven answers **“Come.”** Neither line changes the actual latch state. | **ODO:** “Jori Fennel.” The script must select the line from observed state, not make Jori prophetic about a failed latch. |
| 6 — Bel Fen, adult hem worker | **“Latch crossing 6. Lead Bel Fen to the Coat Refuge.”** Bel waits until her own request, not indefinitely after all others. **BEL:** “Did he ask you to save the papers?” **IVEN:** “He hasn't asked me anything plainly.” **BEL:** “He will.” | **ODO:** “Bel Fen.” He leaves room below her name. **BEL:** “You were already over here, Odo. Put your own name down.” His non-deed presence is explicitly accounted for; no seventh rescue receipt is awarded. |

**Mandatory transition after six acknowledged arrivals.** Bel touches the back of Odo's sheet. He has not yet written his own name.

**ODO:** “If the central copy changes now, they can refuse the transfer.”

**BEL:** “Who told you that?”

**ODO:** “Dorn's office. Her order. I put six workers into storage occupancy. I thought I'd correct it after we were inside.”

**IVEN:** “And you?”

**ODO:** “I'm staff on the rail. I was never in the room total.”

**BEL:** “There. You can say it correctly.”

He writes his own name in the margin, not as a rescued worker. Iven does not forge an extra certification to make the numbers tidy.

**Failure/retry.** A worker stopped short remains unconfirmed; continue the escort or reset on actual failed attempt. Certified arrivals do not return to the danger lane. An unaffordable limb replacement uses A.3 restaging. There is no unannounced “save all before time expires” branch and no off-screen press death during conversation.

**Exit/change.** `state.hem_rescue = 6`; emergency resolved; SC-L2-03 available. Odo's admission is heard by Iven and Bel. The player cannot treat it as a saved recorder testimony yet; the privacy batch will preserve Bel's account. No new persistent flag is necessary for this mandatory transition.

**Disclosure.** Objective: the six named workers arrived, and Odo says he reclassified them under Vaska's instruction. His personal action is admitted; the instruction is testimony pending later corroboration. The empty-room board was false for these workrooms. This does not establish the total population of the lower fabric.

### SC-L2-03 — A seam that drains inward

**Place/time:** Hem House tension-drain gallery, next passage inward. **Present:** Iven; Odo at the safe rail; Bel within the Coat Refuge, outside retrieval range. **Props/geography:** Six paddle/switch pairs; catch bays; readable flow arrows on housings; ground path; nonreporting station and terminal. The word “tension” is a workshop term, not a new simulation of cloth physics. **Entry:** six rescue confirmations; first utility request available; limb fixture/recovery contract in force.

The nearest flow arrow points away from the warm ring, toward the lower fabric. Iven stops at its engraved words. Her first answer comes before Odo has finished looking at the line.

**ODO:** “That line was approved.”

**IVEN:** “I know.”

**EXISTING actions / shared emergency.** Tension-drain failure sends pulses toward the occupied seam route. One shared emergency active. Each request needs the paddle hit, bypass closure, certification and saved acknowledgement. Switching locally protects these refuges; it does not stop all downstream water. The incoming water is presentation of stakes, not an unsupported fluid puzzle.

| Beat | Full objective and dialogue tied to action | Acknowledged result |
| --- | --- | --- |
| 1 — Cutter bypass | **“Hit cutter paddle; close cutter bypass.”** On hit the housing knocks twice. **ODO:** “That sound—” **IVEN:** “The paddle's stop. Watch the switch.” She does not declare every tap elsewhere explained. | **“Cutter bypass confirmed.”** Local pulsing stops at that housing. |
| 2 — Carrier bypass | **“Hit carrier paddle; close carrier bypass.”** The landing bay is beyond a short ground detour. **ODO:** “I could fetch—” **IVEN:** “Stay behind the rail.” The player retrieves; no NPC limb-fetch action. | **“Carrier bypass confirmed.”** Odo stays with the refuge list rather than becoming an action follower. |
| 3 — Mender bypass | **“Hit mender paddle; close mender bypass.”** Beside the switch, a test plate bears **“LOWER RETURN — ACCEPTED: I. RILL.”** The inscription is mandatory readable text on interacting with the bypass. **ODO:** “Rill. That's you?” **IVEN:** “Yes.” | **“Mender bypass confirmed.”** Iven's authorship is now public between these witnesses; whether she performed the test remains undisclosed. |
| 4 — Lamp bypass | **“Hit lamp paddle; close lamp bypass.”** **ODO:** “You signed it. You can tell them it's safe.” **IVEN:** “Not from here.” The player must still close the physical switch. | **“Lamp bypass confirmed.”** A refusal to overclaim does not erase the signature or undo the utility work. |
| 5 — Washer bypass | **“Hit washer paddle; close washer bypass.”** The service note reads **“Inspect the lower return in person.”** **IVEN, on reading:** “That instruction is mine too.” | **“Washer bypass confirmed.”** The note prepares the later unperformed-test revelation; it is not new objective proof that inspection occurred. |
| 6 — Hem bypass | **“Hit hem paddle; close hem bypass.”** At the closed switch a second two-short, one-long splice lies beside an arrow toward the counterweight service route. **ODO:** “Is that a route mark?” **IVEN:** “It's how Tern leaves one.” | **“Hem bypass confirmed.”** At six receipts the drain emergency resolves locally. The inner route remains physically barred by the boss. |

**Failure/retry.** A visible paddle knock alone is not switch completion. A bypass cannot certify on an inferred success. A limb lost by regeneration must actually be replaced or the encounter restaged under A.3; script no healing valve. On attempt_failed reset that pair only. If a limb lands near a civilian, use the separated bay and actual 48 px priority, never an unexplained pickup through another person.

**Exit/change.** `state.hem_utility = 6`; shared emergency resolved; SC-L2-04 available. Every player sees the signature and lower-return inscription through required switch interaction. Optional inspection adds no vital clue or alternate ending flag.

**Disclosure.** Objective: Iven's signature is engraved and she acknowledges it. Inference: she had responsibility for approval. Not yet established to Odo or Bel: that she substituted upper-floor measurements. The continuation may deepen that fact, not reveal a different signer, stolen identity or magically altered plate.

### SC-L2-04 — A voice with a room in it

**Place/time:** Hem House observation walkway, after bypass certification. **Present:** Iven, Bel and Odo on the refuge side. Other workers remain in their acknowledged refuges. **Props/geography:** Six recorder/camera pairs looking into the six emptied work niches; ground walkway; nonreporting refill at the near end and disclosed reporting refill at the far end; safe certification terminal. The vacancy board still reads its false central classification. **Entry:** six utility confirmations; first privacy request available.

Odo straightens the central vacancy board without changing its words. Bel sets his handwritten list underneath it.

**ODO:** “Don't put my name in the recording.”

**BEL:** “Your name is on the local list.”

**ODO:** “That's different.”

**BEL:** “Yes.”

**EXISTING actions / shared emergency.** The emergency is a false vacancy record about to become the unopposed account of the seam route. Activate the shared emergency. Each beat starts a recorder, presents the actual testimony, then requires a camera hit, terminal hold and saved acknowledgement. Iven can choose the farther local refill over the nearer logged one; no conversation erases an incident. At six required camera hits the capacity-five resource makes refill logistics tangible without demanding a new ammunition type.

| Beat | Start/read recording, then hit named camera | Result after acknowledgement |
| --- | --- | --- |
| 1 — Cutter room | **“Start cutter recorder. Hit cutter camera.”** **DEMA:** “Dema Soot. I was cutting when the board said vacant. My knife is on the bench. I left it there.” | **“Cutter testimony confirmed.”** The knife is corroborating visible detail, not an obtainable weapon. |
| 2 — Carrier room | **“Start carrier recorder. Hit carrier camera.”** **RUSK:** “Rusk En. I carried six racks out. Then I walked out without one.” | **“Carrier testimony confirmed.”** His count concerns racks, not an invented resident total. |
| 3 — Mender room | **“Start mender recorder. Hit mender camera.”** **TAVI:** “Tavi Loam. I was told to keep working until the transfer. I did.” | **“Mender testimony confirmed.”** Continuing to work was not consent to abandonment. Do not add such an inference to the UI. |
| 4 — Lamp room | **“Start lamp recorder. Hit lamp camera.”** **ENNA:** “Enna Voss. There were six of us in the workrooms. There are six of us in the refuges.” | **“Lamp testimony confirmed.”** Their witnessed arrivals support this local claim; it does not make Odo disappear from the separate staff rail. |
| 5 — Washer room | **“Start washer recorder. Hit washer camera.”** **JORI:** “Jori Fennel. The water was coming back through the seam. The bypasses stopped it here.” | **“Washer testimony confirmed.”** Local success stays local in the record. |
| 6 — Hem room | **“Start hem recorder. Hit hem camera.”** **BEL:** “Bel Fen. The workrooms were occupied. Odo Fen told us Superintendent Dorn ordered him to mark us as storage occupancy. He did it. He helped us out today. Both are true.” Odo stays present; he neither interrupts nor grants retroactive permission. | **“Hem testimony confirmed.”** Set `state.headcount_heard = true`. Six receipts resolve the shared emergency; the contrary account is acknowledged. No claim that Vaska has listened to it. |

At the sixth camera, Iven's actual shot interrupts a camera turning back toward the now-empty workroom. Do not automatically fire on the end of Bel's line. Her testimony remains available as readable text on the recorder after the camera is struck.

**ODO, after physical completion of the last hit, before confirmation if still pending:** “Will they keep that?”

**IVEN:** “It hasn't confirmed yet.”

After acknowledgement, if the player interacts with him:

**IVEN:** “It's saved.”

**ODO:** “I meant the other list.”

**IVEN:** “Keep it yourself.”

This small optional exchange requires no new persistent state and promises no remote upload menu.

**Failure/retry.** A camera disabled before recorder start is not compliant evidence; reset the failed attempt. A miss while active can be retried after refill. A floor smear cannot carry a voice. Pending preserves the distinction in Iven's answer; do not deliver the “saved” line early. Certified recordings remain available on a restored visit. The privacy batch does not rewrite the supply manifests or change the central board by magic.

**Exit/change.** `state.hem_privacy = 6`; `state.headcount_heard = true`; emergency resolved; boss approach available at 49 total service/closure certifications across the route so far: intake 25 plus Hem service 24. Closure is still outstanding.

**Disclosure.** Objective: witnesses make these recorded statements; Odo already admitted his action in person. Bel truthfully attributes the order to Odo's account, not to a command she personally overheard. The allegation is strong but not omniscient proof of Vaska's entire plan. No future engine dialogue may say Bel personally witnessed the superintendent issue it.

### SC-L2-05 — The Hemmer keeps its margin

**Place/time:** Hem House inner seam gate and counterweight stair foot, before the fabric warms for its next work shift. **Present:** Iven; Odo and Bel behind the refuge barrier. **Boss:** The Hemmer, a powered closure press whose service jaw is exposed only in recovery. **Props/geography:** Marked press lane; ground route connecting safe waiting bays and a service-jaw firing position; nonreporting refill and accessible limb catch bay behind a divider; closure terminal at the inner gate. No two protective relays here: that encounter is reserved for the orchard. **Entry:** all four Hem counts equal six; boss dormant; Bel's testimony already acknowledged. No uncounted workers remain in the workroom fixtures.

The central board says **“VACANT — CLOSE SEAM.”** Odo takes his handwritten list down, hesitates and folds it into his workshirt. Bel's coat is still on the refuge rail. He has not fixed the central record by hiding his list.

**ODO:** “The closure won't read our copy.”

**IVEN:** “Then stand back from the closure.”

**BEL:** “I'm already back.”

**EXISTING actions / combat score.** The player enters the approach and activates the existing boss cycle. Use recovery-only accepted hits: renewable projectile at the exposed jaw where supported by retained exposed-hit behavior, or retained limb throws; no new projectile damage value. The limb path is the performable baseline when an integration's projectile effect is unresolved. Safe geometry supports retrieval without jumping or relying on an absent evade. A miss is not a dramatic concession that defeats a health phase.

1. **Dormant → telegraph, first phase.** The press raises its jaw. Text: **“Press preparing. Clear the marked seam.”** A continuous ground path leads out. The visual mark and text duplicate any warning sound.
2. **Active → recovery.** The press crosses its fixed swept lane, then the service jaw opens. Text: **“Recovery — service jaw exposed.”** The player chooses when to hit it. A protected hit reports **“Protected”** and consumes the actual projectile/throw without hidden progress. Repeating the cycle is allowed.
3. **Transition, second phase.** The board advances to **“TENSION HOLD.”** Bel moves her coat farther along the refuge rail, out of Odo's reach. **BEL:** “Watch her. Leave the coat.” Combat repeats its retained telegraph, active and recovery stages; no civilian starts fighting and no new cloth-snare mechanic appears.
4. **Transition, third phase.** Board: **“FINAL HEM.”** Iven can return to the safe refill or recover a limb, giving up an exposed window rather than taking mandatory damage. Odo calls **“The next one's late.”** This is anxious advice; UI and actual telegraph, not his claim, govern the safe interval. Do not change attack timing merely to vindicate him.
5. **Pending.** On the last accepted recovery hit the jaw stops. Text: **“Hemmer stopped. Awaiting saved defeat.”** Odo moves one step toward the barrier, not through a still-locked gate. The player may wait safely; no “victory” closure flag is set by the collapse animation.
6. **Defeated and closure.** Durable acknowledgement sets `state.boss_stage = defeated`. Prompt: **“Defeat saved. Hold closure terminal.”** The player holds; closure remains pending until its own saved confirmation. Then `state.hem_closed = true`. `state.campaign_certifications = 50`: two locations × 25. The onward gate opens; other district closures are not presumed complete.

**Failure/retry.** Actual boss failure restages its valid entry with all 48 service receipts and the intake closure intact. Pending results reconcile before any repeat. The current attempt's reset never erases Bel's recording or invents a different testimony. Limb/health exhaustion follows A.3, not a restorative boss transition. A failed rehearsal is not the canonical Stillness ending.

**Mandatory exit narrative.** At the safe stair foot, Odo looks back through the gallery rail at the engraved test plate. Bel stays where she can hear. A further splice continues along the counterweight service route. A short damaged maintenance message is fixed there, physically carried through the recorder chain rather than broadcast live.

**TERN, recorded:** “The counterweights can hold the seam if the lower return's clear. Erri has the test strip. Don't tell them what the plate says. Look at the strip.”

The readable transcript carries the same instruction. Tern's voice has not acquired knowledge of the day's six rescues. Iven looks back at the engraving of her name. This business neither assumes an attached hand nor detaches a limb.

**ODO:** “Will your signature get us through?”

**IVEN:** “It's mine. It doesn't tell you the return is clear.”

**ODO:** “But you checked—”

**IVEN:** “I signed it. I need to see Erri's strip.”

Set `state.signature_named = true`. She has admitted responsibility, not yet given the complete account of substituting measurements. The later revelation must force that distinction into the open, not reverse her acknowledgement.

Bel folds the upper edge of Odo's list so the names stay visible when he puts it away.

**BEL:** “When you find him, don't make him answer while you're still working.”

**IVEN:** “I don't know how long I've got.”

**BEL:** “Neither do we. We can still sit down.”

Bel sits. Odo remains standing a moment, then sits beside her without laying his coat over the names. The player can stay for this silence or walk to the onward gate; waiting grants no hidden score and consumes no emergency deadline.

**Exit/change.** The next location begins beyond this acknowledged gate. `state.splice_seen` remains true, `state.headcount_heard` and `state.signature_named` remain true; the waste-incident consequence retains the player's actual choice. Seli and the six Hem workroom adults have witnessed, local outcomes; none is teleported into the orchard. Tern's present survival still needs later confirmation. Erri and the physical strip, already introduced as causal necessities, must supply the next disclosure before the final chamber.

**Disclosure boundary for the continuation.** Objective: Iven signed the lower-return approval; that plate does not prove a completed inspection; Erri holds a test strip according to Tern's earlier recording. Iven knows she signed without doing the lower test. Odo and Bel can infer evasion but cannot yet quote its exact method. The audience may suspect the same. Do not show a flashback of the false measurements before the strip scene, absolve Iven with a stolen signature, or turn Tern into the machine. The next half must pay off the real human choices already made, not replace them with a hidden controlling force.

*The opening ends on playable safe ground. The remaining location scenes and six saved ending stages continue Part B; Part C then completes the ledger and compatibility mapping. No runtime or artistic acceptance is asserted by this stopping point.*
