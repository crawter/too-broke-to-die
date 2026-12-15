# The Last Receipt

Production Design Document · Revision 4 · Compact edition

**Product:** original, offline, single-player 2D industrial neo-noir action/adventure for Linux x86-64 and Steam distribution. Target retail price: USD 4. Working title and English source script retained. Story and scope are adopted under delegated owner authority, subject to the corrections incorporated here; execution and qualification are not implied. This edition supersedes Revision 3 as a complete maintained document; do not combine its screenplay or asset schedule with an earlier edition.

## 1. Product and scope

A fixer in a port where grafted limbs secure debts must choose whether to expose the false clearance she signed seven years earlier. The player runs, fights, throws and temporarily removes limbs, completes short practical jobs and reaches the public counter with evidence. The story is carried by actions, brief conversations and a handful of documents.

**Launch scope:** ten short, linear levels in two acts; two staged encounters; one ending. Aim for 45–75 minutes on a first clear, including reading and ordinary retries. This is an adopted design target, not a measured duration. L1–L5 are the first playable production milestone, not a separate paid game or a promise of future content. Build and approve L1 before expanding. All ten levels use the same controller, four service families, common interfaces and a small shared art library. No branching dialogue trees, voice acting, elaborate cutscenes, loot economy, skill tree, open world, new enemy AI system or simulated legal economy. No requirement to use every mechanic in every level. Ship the complete minimum game, not a vertical slice. Linux and Steam are the only current targets; other platforms are deferred.

**Quality:** responsive movement; readable silhouettes and hazards; a consistent visual identity; an intelligible human conflict; a finish without crash, softlock or lost committed progress. G5 includes comparison of gameplay feel, visual readability and observed performance against an identifiable actual Astra build under comparable conditions; it cannot substitute for these acceptance criteria. If no such build is available, record that comparison as unverified, not passed or replaced by another reference. The price is a scope constraint, not an art-quality excuse.

**Ownership:** Screenwriter writes facts, characters, playable scenes and final dialogue; Director designs what the player sees/hears and reviews staging feasibility; Game Artist creates the reference and asset plan; image executor produces candidates from approved jobs. Game/level design is a responsibility of the director with engineering input, not a new bureaucratic department. A story defect returns to the writer; staging and asset defects return to their respective owners. Approve concept and script before dependent art; approve the first gameplay screen and body rig before variants. Reviews must address actual work, not the presence of headings. This document revision performs no independent review, code execution, asset generation, Astra comparison or human playtime measurement. Adoption of the design is recorded in §13; production approvals and measured results remain separate evidence.

## 2. Mechanics and implementation baseline

Source status: Revision 2 reports reading branch `hexforge/auto/1900eae1-desktop-lifecycle-a2`, head `bd6125fd2ea5` (2026-11-14); main was only a README. PR #49 had reported unfinished integration and apparent merge conflicts; its record was not reread. The consolidated head is not verified by this document revision. These are inherited code observations, not live behavior or approved balance. Repeat the source comparison and run the real game on the designated base branch after consolidation. Retain the mechanisms, not any old title, characters, paths, catalogue, text, art or saves. The old manifest was reported non-final with no exports. No reusable source art has been established.

### 2.1 Leg-Dependent Movement, Jump, Drop-Through and Evade

- Speed depends on attached legs. Two legs: run 320, jump 760, evade 650. One leg: run 230, jump 620, evade 440. No legs: run 120, no jump, no evade.
- Jump: a jump press is buffered for 15 ticks. A forgiveness window of 12 ticks after leaving the ground still allows a jump. One jump per ground contact. Releasing the jump input early cuts upward speed to a cap of 280, so jump height is variable.
- Gravity 2200, downward speed capped at 1000.
- Drop-through: pressing down with jump while standing on a marked drop-through platform lowers the player through it for 22 ticks.
- Evade: a buffered input starts a timed dash of 22 ticks in the facing direction. It needs at least one leg, a free action state, and an expired cooldown. It gives immunity to ordinary damage for the first 15 ticks. The immunity interval is part of the evade. The cooldown is 78 ticks and starts with the evade. Lethal volumes still kill.
- Source of these timing values: the simulation package's timing file, read at the branch head. Tick rate is 120 Hz, so 15 ticks is 125 ms and 78 ticks is 650 ms. These are starting values.
- Attacks slow running to 80 percent. Interaction, limb removal, hurt and death states stop horizontal control.
- Every tick is deterministic. An invalid tick changes nothing.

### 2.2 Limbs: Attachment, Removal, Loss

- The player has four sockets: left arm, right arm, left leg, right leg. The player selects a socket.
- Remove: a stationary, grounded channel of 350 ms. It needs more than 8 health and costs 8 health. The removed limb becomes a loose object. If an arm remains, the player carries it.
- Replace: a stationary channel of 400 ms attaches a matching loose limb into its empty socket.
- Regenerate: a held channel of 1500 ms restores all limbs, clears loose limbs and starts a new limb generation. It is refused when no limb is missing. RF-12 additionally protects unsaved attempt evidence as specified below; it does not change channel duration, health or regrowth fiction.
- **RF-12 — evidence protection:** at both channel start and channel completion, refuse regeneration while an active attempt holds an evidence limb on a receiver or pressure plate and the proof is not yet durably saved. On refusal, do not restore limbs, clear loose limbs, advance the limb generation or remove the evidence weight/latch. Publish a typed rejection reason through the session to presentation, with a stable reason code and a visible English catalogue message: “Save the proof before regenerating.” The engineering implementation owns the exact code identifier and must document it with its boundary tests; this PDD does not assert an inherited identifier exists. Recheck at completion even if start was allowed. Evidence-ready and pending are not saved proof; only the exact durable-save acknowledgment releases this protection. Normal reset/abandon recovery still uses the existing attempt transition and commit contract, never an evidence-destroying bypass.
- Capability follows the limbs. Legs set run, jump and evade (2.1). Arms gate melee strength (2.3) and every throw (2.4, 2.5).
- Any interruption cancels a channel. Presentation events (pain, blood, capability change) are emitted on removal.
- A settled loose limb can weigh down a pressure plate. Retrieval removes that weight; regeneration removes it only when RF-12 permits regeneration. Plate limbs outside unsaved active-attempt evidence retain the normal rules.

### 2.3 Combat: Arm-Dependent Melee

- Melee has three committed intervals: windup 15, active 10, recovery 30 ticks. With no arms the recovery is 36.
- Damage and reach depend on arms. Two arms: 22 damage, reach 48. One arm: 16, reach 48. No arms: 10, reach 32.
- A strike does not pass through solid cover. Each target is hit once per attack.
- The player has health to 100. A marked medical pickup restores 25 and stays available at full health.
- Protected civilians exist as adults who can be incapacitated. This is a rule of the mechanic. Who they are is replaced content.
- Enemies have telegraph and recovery phases, in melee and ranged kinds. Hits resolve in a fixed order after releases.

### 2.4 Refillable Thrown-Projectile Resource

- The player holds a counted resource with capacity 5. A throw needs at least one arm and one unit. Throw timing: windup 12, active 6, recovery 30 ticks.
- Projectile speed 600 under gravity 1400. A trajectory preview uses the same rules as the real throw.
- Refill: a held interaction of 180 ticks at a marked station. Stations are unlimited. Marked pickups add one unit and stay when the resource is full.
- A hit on a regular enemy deals 8 damage and distracts it for 144 ticks, then gives it 240 ticks of immunity to distraction.
- Marked target kinds: receptor (accepts a task-bound impact), machinery (blocks only), source (stops a spawner for 240 ticks, then a 480-tick cooldown), and boss (damage 8 and a 30-tick stagger, only in an exposed recovery, once per recovery).
- A hit on a floor leaves a temporary non-damaging surface mark that changes footing for 480 ticks. Preserve the measured footing behavior; replace its visual presentation.
- Rejections give a reason: empty, no arm, not at a station.

### 2.5 Limb as Thrown Projectile

- A carried limb can be thrown instead of the counted resource. Speed 650 for an arm and 600 for a leg. Gravity 1600. Preview range 600. Flight ends after 240 ticks.
- Damage: 25 for an arm, 35 for a leg. One bounce at 35 percent speed. After impact the limb is a settled loose limb.
- A thrown limb can latch a marked receptor that a task needs. RF-12 protects the held evidence until its proof is durably saved.

### 2.6 Context Interactions

- One interaction input. The target is chosen within 48 units. Priority: a carried limb's socket, then a nearby protected adult, then marked service targets, loose limbs, movable props and refill stations by distance.
- Most interactions are holds, default 36 ticks, with a visible progress value. Moving the player, taking damage or leaving range cancels the hold.
- A refused target shows a reason and consumes nothing. Examples: needs grounded stance, needs a weighted plate, area threatened. RF-12 regeneration refusal likewise has a published reason code and visible text, not only a baseline check.
- Movable props are pushed by walking into them. A weighted plate, loaded by a movable prop or a settled limb, can enable a latch.

### 2.7 Service Attempts and Statuses

- A task family is selected at a protected console by a completed hold. The player accepts, resets or abandons an attempt. Only one attempt is active.
- Four task families exist in the source, described here by mechanic only: push-to-target (move a movable prop to a marked zone); escort through a gate and a timed hazard (weight a plate, latch a gate, lead a protected non-player character to a safe zone); throw-to-receptor (throw a limb into a marked receptor, then operate a switch); timed record-and-strike (start a timed record, then hit a marked target with the projectile resource). The family structures are mechanics. Their scenarios, props and texts are replaced content. Freight uses the supply family, Deposit the utility family, Passage the rescue family and Witnessed Act the privacy family. NPC following is confined to the active Passage attempt's bound actor and latched gate; validate content to reject following outside Passage. L3-S3 uses an off-screen authored exit, not escort/follow behavior.
- A ticket has status `available`, `blocked`, `active`, `evidence_ready`, `pending`, `attempt_failed` or `certified`. The simulation reports the first four of these as transient work. `pending` means a completed action waits for a durable save.
- The player completes an attempt by holding a certification terminal once the evidence is ready. RF-12 remains in force through evidence-ready and pending until the proof is saved.
- The world freezes while a transition waits for a commit. A reset rebuilds the local area and keeps the living player.

### 2.8 Durable Campaign Certification and Receipt

- The campaign validates a complete authored catalogue and prepares transitions. It does not persist them. The caller commits.
- Accept, reset, abandon, certify and boss victory each produce a proposed snapshot. Simulation publishes the result only after storage reports the exact proposal as saved.
- A certification produces a receipt that holds the evidence, the attempt number, the order and a consequence. Applying the same certification again returns the same receipt. A conflicting payload is rejected.
- Prerequisites gate acceptance. An attempt number counts accepts and resets. The inherited source starts an emergency stage on batch completion; this campaign disables automatic emergency batches and uses only the two explicit authored encounters in §4.
- Once the ending begins, the campaign accepts no more changes.
- The size of the catalogue and its batches is content and is replaced.

### 2.9 Staged Boss Encounters

- Stages: `dormant`, `telegraph`, `active`, `recovery`, `transition`, `pending`, `defeated`.
- The boss is protected in telegraph, active and transition, and exposed in recovery. A required relay can keep it protected in recovery. Attack targets are locked once at the end of the telegraph.
- Three health phases. A health threshold ends the current attack and starts a transition.
- At zero health the boss moves to `pending`, and combat stops until the save is acknowledged. Then it becomes `defeated`. A restored save starts a defeated boss as defeated.
- A boss needs the previous receipts as prerequisites. A closing terminal, held after victory, produces a closing certification.
- The encounter starts when the player crosses into the arena zone.

### 2.10 Presentation Contract

- The session publishes only completed simulation state to the renderer. Positions may be interpolated. Actions and projectiles may not.
- It publishes warning markers for telegraphs, active danger, protection or exposure, interaction targets, refuge areas, trajectory preview and impact kind, and a reason code for each rejected action, including RF-12 at regeneration start and completion. Catalogue text makes that reason visible; the renderer never infers evidence ownership.
- Darkness or style must never hide this information. This supports the legibility rule in the visual parts.

The above contracts remain the starting point for engineering, with RF-12 an explicit required correction rather than a claim about inherited behavior. Retain the service and boss lifecycle and the exact prepare → commit → publish boundary. Source parameters may be tuned only after comparison and approval; no story-specific invulnerability, resurrection, slowed regeneration or arbitrary legal power is added. Reuse the engine's existing reset/failure path; no new supernatural death fiction.

## 3. Story bible

### The city

Marrow Bay is an estuary port with a poor lower quay, a raised commercial district, drainage works and a central Registry. Its technology is mechanical and electromechanical: graft collars, wired counters, paper duplicates, freight gates and pumps. The period is fictional. Graft surgery began as a practical treatment for amputees. Payment plans brought it to people who could not afford surgery, then lenders took security over fitted limbs. Disputes over duplicate pledges led to the Registry's creation. Its clerks really do prevent fraud; its contracts also let creditors take a worker's means of earning a living. Natural limbs and ordinary possessions remain outside this particular collateral system. Not everybody has grafts. Nothing in the city makes an unregistered person physically nonexistent.

A ward lacks independent standing for certain licensed transactions. Wards can live, work and testify; filing certain documents requires a licensed witness. Wren's Tally is a neighborhood cooperative, not a revolutionary army. It pays for repairs and food, keeps its own records and argues over how to use its money. Four households now use buildings near the abandoned Pier Nine clinic. A new sale includes that land and will close their access. The sale relies on the old vacant-site clearance to proceed without considering those claims. The cooperative needs the transfer stayed, not the Registry destroyed.

### Binding world rules

| ID | Fact | Consequence for play/story |
|---|---|---|
| W-GRAFT | Fitted collars accept removable, matching limbs. Detaching costs health; an ordinary loose limb does not heal. | Existing body mechanics; not every citizen can detach natural limbs. |
| W-LIEN | A pledge attaches to an identified graft under contract. Repossession requires a writ. A person is not property merely because a limb has no mark. | Rook has limited authority and can exceed it. |
| W-SEAL | A transfer hold locks the specified property gate. Routine switches cannot bypass it. A licensed field witness can operate a separate emergency release at the original gate, even after submitting a clearance. It opens the gate, suspends the transfer and logs the witness for investigation. The filed clearance remains on record. | Historical gate operation has one concrete mechanism. Current maintenance passages and the final security lane are outside the old gate circuit. |
| W-RECEIPT | A receipt is a registered account of an act, not reality itself. Corrections append; originals remain. | Save/receipt behavior is a software contract; an inaccurate official description can coexist with a truthful event. |
| W-REBLOOM | Sol alone has been observed regenerating fitted limbs. Regeneration takes the unchanged source channel, restores no health and destroys/clears her corresponding loose limbs only when allowed by RF-12. | No infinite sale of spare limbs; no story-imposed slowdown or resurrection. The underlying cause is unknown. Unsaved active-attempt evidence on a receiver or plate prevents regeneration, with a visible reason. |
| W-BALLAST | Harbor tally weights are cheap counted projectiles. Refilling chests and marked receivers are ordinary equipment. | Retain capacity, impact, timing, distraction and floor-mark behavior; use a visible grit/scuff mark for the latter, not an invented damage effect. |
| W-WARD | Licensed escorts can file passage for a ward; witness submissions can include ward testimony. Ordinary bailiffs use restraint, not a universal prohibition on killing. | Ansel is a protected adult; incapacitation is not treated as moral punishment. |
| W-CLOSE | A timely dispute naming a prior clearance, a documented contradiction and an accountable filing witness stays the associated sale until inquiry. A witness filing a sworn declaration must verify it personally at the counter. The dispute neither erases the original nor cancels debts or establishes criminal liability. | One fixed closing receipt. The deadline follows story order, not an invisible countdown. |
| W-TIDE | The lower city floods on ordinary tidal cycles. | Lethal water is marked; evade never makes it safe. |

### What happened at Pier Nine (author's model)

| ID | Event |
|---|---|
| F1–F2 | Sixteen years ago Thessaly developed the graft collar. Two years later Hale established the Registry to stop multiple claims on the same limb. Both acquired power through genuinely useful services. |
| F3 | The Concern tested a regrowth preparation on clinic wards, including Ilka Adeyemi, without individual consent. Thessaly knowingly used the ward roll instead of consent. The transfer office received an occupancy annex indicating active clinical use. Hale initialed its receipt. |
| F4 | Seven years ago, while the clinic site was being transferred, the old freight gate was locked. The adapted building lacked an internal release for this gate. A separate staff passage existed but was not reachable from all wards once smoke spread. Sol, the field witness, controlled the external emergency release. Filing the clearance required her to confirm that the lot was empty. |
| F5 | Fire began. Sol heard knocks from the occupied side. The duty office told her the final transport had left and routine release would follow immediately. Using the emergency release instead would suspend the transfer and trigger a licence investigation. She was supporting her mother's graft repayments and had already been warned over a previous disputed job. She signed an empty-site clearance at 02:13 without checking. |
| F6 | Routine release did not arrive. Sol waited and called the office rather than operate the still-available emergency control. At 02:24 she finally used it herself. The delay impaired rescue; sixty-one people died. No claim is made that opening earlier would have saved all of them. The ignition cause was never established. Sol entered with responders and suffered burns; later amputations required four grafts. |
| F7 | Thessaly used the last known preparation during her treatment. She survived and later regenerated missing grafts. The other known participants died in the fire; nobody has demonstrated that the preparation caused her ability. |
| F8–F9 | After the fire, the Registry suspended Sol briefly, then restored her qualification. Hale approved a public summary omitting the annex; the suspended sale was reopened using the old clearance. Sol accepted reinstatement without asking how. She left salaried work. Her mother later died of unrelated illness; Sol still pays the loan. The original folio remains in the archive. Ansel, formerly a copyist at the clinic, escaped by the staff route; he retained an index slip and an incomplete duplicate roll. He helped create the records that treated patients as wards rather than consenting subjects. He did not see Sol sign. |
| F10 | A new transfer threatens the cooperative's refuge and relies on the old clearance. The cooperative has an index number but not the restricted annex or a witness to the gate delay. Wren has a member with standing file a cross-reference to the named witness, whose next receipt carries the reference. Sol, as the original signer, can request the complete folio. The cross-reference is not itself a dispute. The Concern obtains a writ requiring Sol to appear at a hearing about a claimed research-service obligation from her treatment contract. It pressures Rook to deliver Sol directly to its clinic instead and pays more for her than for an ordinary debtor. The writ does not authorize an examination or forced delivery to the clinic. |
| F11–F12 | The game: Sol tries to remove the reference and keep working. The Tally needs her to file the dispute. She learns the annex was received before her clearance and that the sale still relies on it. When she requests the programme's folio, the archive clerk procedurally notifies the Concern as the programme holder; that notice explains Thessaly's arrival, not a new surveillance power or denial of Sol's access. She finally submits her own account and obtains the stay. |

The city does not know why the graft regenerates. The author leaves ignition and regrowth ontology open; the known causal links above are not open. Sol remembers her decision throughout. Early silence is deliberate avoidance, not a fake memory loss or a twist requiring an omniscient narrator to lie. The only extraordinary event shown objectively is regeneration. The knock at the old gate is her perception, not independent evidence of a haunting.

### Cast: choices, not moral labels

| Person | Ordinary life and ability | Fault / pressure | Conduct and change |
|---|---|---|---|
| Sol Varga | Former field witness, competent fixer; knows freight, old terminals and when a client is cheating. Sends regular loan payments. | Wants to keep her licence and avoid being asked about Pier Nine. Resents being treated as an experimental specimen. Can be impatient with people slower than her. | Initially takes Wren's job for the fee and asks to remove the reference. Leaves a profitable settlement unsigned to protect Ansel. Finally admits the delay rather than hide behind the office's fault. No instant redemption or guarantee of forgiveness. |
| Wren Adeyemi | Runs a repair/relief cooperative; makes a little money from licensed work through a partner; missing left arm. Her sister Ilka's daughter lives with relatives. | Uses Ansel's illness and Sol's signature to advance the dispute; spends cooperative resources without everyone's consent. Doesn't know whether a certificate will help her niece. | Pays Sol honestly for the first job but withholds why she selected her. Will risk other people to stop the sale. Keeps an independent copy at the end and makes no demand that Sol be forgiven. |
| Marguerite Rook | Bailiff captain; good at reading contracts and organizing searches. Two pledged legs, one old replacement. | Collection quota, debt and professional pride. Has enforced harmful but valid collections. Knows the difference between a hearing and delivery to a clinic, but initially accepts the convenient broader reading. | Attempts custody because it will satisfy her quota, with the Concern paying more for Sol than an ordinary debtor. After defeat, checks the dispatch and refuses the unauthorized clinic delivery when the discrepancy is undeniable; logs the refusal to protect herself. Her debt and previous conduct remain. |
| Cassian Hale | Chief notary. Built a functioning register; resolves real double-pledge disputes and is patient with ordinary clients. | Protects institutional reputation and his own position. Knew of the occupancy annex, failed to halt the sale and later approved the omission from the summary. | Tries to settle with Sol privately. Accepts the final dispute when the required documents are present and copies/witnesses make suppression costly. Does not volunteer a confession or become a violent boss. |
| Imre Thessaly | A capable surgeon; treats people who cannot pay, including Sol and Ansel. | Used wards without consent; values an extraordinary research result more than patient autonomy. Wants the remaining data and another examination. | Treats Ansel but refuses to admit responsibility for the trial. Provides a record reference while minimizing his own role. Comes to the archive after its procedural notice to the Concern and seeks to restrict the duplicate, without authority to do so. Help does not cancel what he did. |
| Ansel Ferro | Aging former copyist; reads stamps and filing numbers; not a fighter. Needs rest and help with stairs. | Helped prepare the dehumanizing roll and kept quiet after the fire. His records are incomplete. | Offers the slip, not an infallible memory. Identifies his own handwriting and admits what he entered in the consent column. Lives to hear the dispute filed; is not killed to purchase emotion. |

Dialogue is short and practical. Sol asks about payment, route or evidence; Wren talks like a person managing work and bills; Rook uses plain operational language; Hale can be polite without being an aphorism machine; Thessaly switches to clinical language when challenged; Ansel sometimes needs a question repeated. No biography is recited to the player. The major wrongs remain unequal; useful work or a sympathetic debt does not excuse a knowingly abusive decision.

### Evidence and form

| ID | What the player can know | Where |
|---|---|---|
| K1–K2 | Old clearance reference on Sol's receipt; she was the named witness. | L1 |
| K3–K4 | Writ requires appearance, not an examination; Rook sees an unmarked regrown graft. The hoist-office Deposit is ordinary paid equipment work, not a Concern commission. | L2 |
| K5–K6 | Ansel copied the old rolls; the Tally has a partial list and a count of 61. Testimony, not proof of a particular cause. | L3 |
| K7–K8 | Subjective knock; plate records clearance at 02:13 and emergency opening by Varga at 02:24. | L4 |
| K9 | Settlement would withdraw the claim in exchange for silence and examination. Rook states the Concern pays more for Sol than an ordinary debtor. | L5 |
| K10–K11 | Sol's treatment date and a trial batch reference; no causal explanation of regeneration. | L6 |
| K12–K13 | New sale relies on the old clearance; Ilka on the roll. | L7 |
| K14 | Hale acknowledges receipt of the annex and points to the accession. Rook sees the unauthorized destination on the current dispatch. | L8 |
| K15–K17 | Original clearance, received annex with Hale's initials, emergency instructions and release log; the reader's timestamp-clock certification supports the accuracy of the 02:13 and 02:24 entries and their eleven-minute interval, not the truth of the clearance. Inquiry has no ignition finding; Sol's admission confirms what she heard and why she waited. | L9 |

The receipt is first a payment record, then a discrepancy, finally a correction for which Sol is accountable. The old gate and its accessible counterpart form a visual rhyme, not a lecture. The knocks recur once in L9; they never prove an external cause. Rook's pale leg contrasts with Sol's replaceable body without explanatory dialogue. Kafka's threshold and compromised noir testimony are formal allusions, not a borrowed world. The literary methods behind the work (material uncertainty, historical layers, fair clues and psychological specificity) serve the playable story; cosmic horror is not imposed. No decorative occult signs, supernatural final twist, moralizing epigraph or retrospective statement after every level.

## 4. Game structure

One playable route per level, usually 2–3 short spaces. Each has a practical goal, a readable risk, an exit condition and at most one short mandatory dialogue exchange per key encounter. All evidence is inspected outside unavoidable hazard timing. The mandatory service loop appears only where it serves a job; dialogue and observation do not become artificial certified services.

| Level | Primary play | Required service / encounter | Exit |
|---|---|---|---|
| L1 Lantern Quay | Safe tutorial, Freight, small traversal | Freight `t-freight-quay` | Receipt + route exit |
| L2 Brass Stairs | Deposit continuity test, one-arm fight/avoidance, rebloom | Deposit `t-deposit-stairs` | Fee-bearing receipt + rail exit |
| L3 Tally Loft | Timed proof, distraction, short escape | Witnessed Act `t-witness-loft` | Receipt + refuge; Ansel exits off-screen, no following |
| L4 Pier Nine | Evidence, one-leg escort, tide | Passage `t-passage-pier` | Receipt + K8 |
| L5 Counting House Gate | Rook fight, escort | Boss `b-rook`, then Passage `t-passage-gate` | Boss and Passage committed; Act I checkpoint |
| L6 Suture Annex | Short conversation, pressure-floor route | None | Chart/batch observed, exit |
| L7 Drowned Pumps | Environmental timing and freight | Freight `t-freight-pumps` | Receipt + notice/roll observed |
| L8 Counting House Hall | Interview, ordinary patrol avoidance | None | Accession and dispatch observed, stair reached |
| L9 Vault | Weight puzzle, timestamp-clock proof, admission | Witnessed Act `t-witness-vault` | Equipment receipt + documented evidence + declaration |
| L10 Closing Seal | Security equipment encounter, filing | Boss `b-interlock`, closing certification | Both committed, fixed ending |

Seven ordinary service tickets, two bosses, one final closing certification. Order and prerequisite sets are explicit; no simultaneous active service. First boss requires L1–L4 tickets; L5 Passage requires committed Rook victory. Second boss requires all seven ordinary receipts and L9 evidence; closing certification requires committed second victory and the declaration. Source emergency-batch progression must be configured or minimally decoupled so it never inserts an unintended boss or prevents the post-Rook Passage. Verify in proxy build before commissioning boss art. NPC following occurs only in the two Passage attempts; authored arrivals, waits and off-screen departures elsewhere do not activate following.

**Level geometry:** first teach an action in safety, then combine with an ordinary obstacle. Required one-leg jumps/evades must fit the measured one-leg capabilities, not the two-leg route. Zero legs cannot jump or evade; zero arms cannot throw. Give a safe opportunity to retrieve/regrow or reset before a required gap or throw. If detachment puts a limb in the carried state, use the existing limb throw and let it settle on a plate; never assume a separate drop command. No limb may need to serve two plates simultaneously. Latch before retrieval where necessary. RF-12 refuses regeneration at start and completion while an active attempt holds unsaved limb evidence on a receiver or plate; save proof before regrowth clears it. This is a visible rule, not merely an instruction to the player to avoid evidence loss. Health pickups and refill chests precede staged encounters; exact placement follows proxy play. No required collectible on a disappearing platform or behind a hostile interaction. Death/retry restores committed progress per measured engine contract, not fictional resurrection. A short dialogue/inspection is skippable on replay after the observation has been recorded; a one-screen evidence list is enough, no new detective inventory.

## 5. Playable screenplay

English is the source language and the finished game's player-facing language; no voiceover. Brackets describe mandatory interactive behavior, not spoken exposition. A line may be moved within its safe scene for pacing, but facts and consequences must not change. Omit filler exchanges; let the player spend more time playing than reading. This is the working English script for the locale catalogue and any later localization, not a separate future text-generation task to rewrite the plot. The L2 commission, L5 premium, archive notification and L9 clock clarification are non-blocking script improvements; they add no service family or mechanic. Their inclusion here does not certify their playable implementation. The exact L2 work-order wording remains open for coordination with `plan-engine`; its commissioner, purpose, contact requirement and receipt-paid fee are fixed.

### Act I — L1: Lantern Quay

**L1-S1 — Dock.** A freight strap catches at Sol's collar. A worker steadies the crate while she removes and reattaches the arm. [Safe detach/replace tutorial; represent the strap with a simple line between crate and collar, cleared by the scene, not a new mechanic or animation asset. No combat during either hold. Then a safe jump, drop-through and ordinary strike telegraph/evade.]

WORKER: You need a hand?

SOL: Hold the crate. Thanks.

**L1-S2 — Freight.** [Accept; push the sealed crate into the marked delivery zone; hold the terminal; wait for acknowledgment. The receipt is shown as a small card.]

> FREIGHT DELIVERED. Fee approved. Loan deduction recorded. Witness: Varga. Cross-reference: Pier Nine clearance.

SOL: Is the loan deducted? What's that last line?

CLERK: It came in this morning. Were you the witness?

SOL: I used to work upstairs. Print me the number.

**L1-S3 — Exit.** [Ordinary toll bar opens on the receipt. No boss. Rook is visible on the upper landing but does not attack. K1/K2; Sol pockets the paper without answering the clerk's further question.]

### L2: The Brass Stairs

**L2-S1 — Writ.** Rook stops Sol at a landing.

ROOK: Varga? The Concern wants you at a hearing.

SOL: Send me the date.

ROOK: They want you at the clinic first.

Sol checks the dispatch.

SOL: It says hearing. Not examination.

ROOK: Take it up with them.

[She calls an ordinary bailiff. Dodge or strike past the guard. Use one-arm damage/reach if Sol detaches. K3. Rook's pale leg is visible when she steps down; no explanation.]

**L2-S2 — Deposit.** [The existing public receiver terminal displays a work order commissioned and paid by the Brass Stairs hoist office, the ordinary transport office operating the stair-lift and rail cart. The job is a stair-lift continuity test: the receiver's contact closes only on a graft collar, so a graft must sit in the cradle as the test load before the rail cart is released. No new character, sprite or service mechanic.]

> BRASS STAIRS HOIST OFFICE — Stair-lift continuity test. Seat a graft collar in the receiving cradle to close the contact, then operate the switch. Rail cart release follows the test. Fee paid by the hoist office on the certified receipt.

[Working work-order wording for coordination with `plan-engine`, not a claim that exact shared text has been locked. Accept Deposit; Sol removes and throws a graft into the marked receiving cradle across a short gap, hits the switch, certifies and waits for the exact save acknowledgment. The receipt identifies the hoist office as payer, the continuity test as work performed and its approved fee. The receiver remains temporary transport and inspection equipment, not a sale; no limb is purchased or kept as merchandise. RF-12 visibly refuses regrowth while the receiver holds unsaved evidence, including at channel completion. Regrow only after the receipt is saved. The shed limb crumbles, leaving no permanent merchandise. Rook merely sees this; neither she nor the Concern commissioned the job. K4.]

ROOK: What did you just do?

Sol continues up the stairs.

**L2-S3 — Crossing.** [The released rail cart marks an ordinary timed crossing hazard; time the safe passage and exit. Use a supported timed-hazard pattern; keep the cart static if moving machinery is unsupported, with release shown by the existing switch/route state. No damageable boss.]

### L3: The Tally Loft

**L3-S1 — Work.** [On the approach to the loft, refill the five tally weights; hit an ordinary guard to distract him. Show the later immunity marker. No claim that a missed throw distracts. Wren hires Sol for a timed equipment record: start timer, hit marked target, certify. The timed record has an authored tolerance; the L9 equipment test reuses this same pattern.]

WREN: That's the fee. Check it.

SOL: You put that number on my receipt.

WREN: Yes. We needed someone who could file.

SOL: You could've asked.

WREN: Would you have come?

[Sol takes the fee. The ledger beside Wren contains the group's working expenses and a separate list of the clinic dead. K6.]

**L3-S2 — Ansel.**

ANSEL: I copied the roll. The transfer was under this number. I kept the slip.

SOL: I want it off my account.

ANSEL: Then you want the old gate. The release time was stamped on the wall.

[He offers the slip; K5. He does not claim to have seen her sign.]

**L3-S3 — Escape.** An ordinary guard reaches the loft door. Wren refuses to leave the account book. Sol weights the cellar plate with a settled leg or the spare block and holds the latch while Ansel takes the cellar passage off-screen; he knows the maintenance route. [His authored departure removes him from the loft and places him at the safe exit pause, without a following state, escort task or unsupported pathfinding. Sol then takes the short route to that pause. No full escort service or boss.] Sol agrees to take him to the pier to inspect the plate. She is still trying to resolve her own reference. Following remains exclusive to active Passage attempts in L4 and L5.

### L4: Pier Nine

**L4-S1 — Old gate.** [Traverse dry ledges between marked flood windows. Ansel is placed at the authored safe meeting point, not following outside a Passage attempt. Ansel stops to retie his boot; Sol helps when he cannot reach. At the permanently boarded original gate, inspect the brass plate.]

> CLEARANCE FILED 02:13 — VARGA\
> EMERGENCY OPEN 02:24 — VARGA

ANSEL: Eleven minutes.

SOL: I can read it.

He looks at the empty emergency-release housing, its red paint mostly gone.

ANSEL: You were here, then.

SOL: Yes.

[Subjective knock: once, then twice. Caption identifies Sol's perception, not source. She steps away; Ansel does not react to the sound. K7/K8.]

**L4-S2 — Maintenance grille.**

ANSEL: The other passage is round the corner.

[Accept Passage. The new grille and its plate are visibly separate from the old gate. Throw a detached leg onto its plate and let it settle, latch the grille, escort Ansel along the dry path during the safe flood window to refuge, certify. If an ordinary hit incapacitates him, use the retained recovery/refuge action. RF-12 refuses regeneration at start and completion until the proof is saved, with the visible reason.]

ANSEL: I'll wait here.

SOL: Go up another step. It's drier.

[She follows, missing a leg. No appraiser fight or additional cutscene. The historical gate stays shut. After certification Ansel waits at refuge; any final staging adjustment is authored, not ongoing NPC following.]

### L5: Counting House Gate

**L5-S1 — Offer.** [Inspect a brief settlement at the counter: Concern withdraws the appearance claim if Sol withdraws her interest in the clearance and submits to a confidential examination. K9. No decision tree.]

CLERK: If you sign, I can clear the reference before lunch.

SOL: And the examination?

CLERK: They have a room ready. You'd have to go straight there.

SOL: Who takes him through?

CLERK: He'll need another witness.

Ansel is resting below the counter. Sol looks at the clinic destination and the bailiffs on the stairs. She returns the paper unsigned.

**L5-S2 — Rook.** [Ansel waits at a protected point before the arena. Refill and recover.]

ROOK: I need one more collection this quarter. My left leg's already on the notice.

SOL: There's no delivery order. It says hearing.

ROOK: They'll count it if I bring you in. The Concern pays more for you than an ordinary debtor.

[Three-phase staged fight against Rook. She wants to restrain Sol, not kill Ansel. See encounter specification. After committed defeat she sits on the step, winded, hook out of reach.]

ROOK: Go, then. I can't catch you like this.

Sol calls Ansel. Rook keeps the writ. [He waits at the Passage entry until acceptance; calling him does not enable following outside that attempt.]

**L5-S3 — Passage.** [Accept Passage after committed victory. Use a spare block on the plate, latch the separate refuge grille, guide Ansel across the short marked hazard in its safe window, then certify under Sol's name.]

WREN: You could still settle it.

SOL: I know. Has he got somewhere to sleep?

WREN: Here.

> PASSAGE CERTIFIED. Filing witness: Sol Varga. Pier Nine reference retained.

Act I ends with Ansel safe and Sol publicly connected to the dispute. Rook's debt is unresolved. Sol is not yet volunteering the truth about the fire. The first act has its own practical resolution without pretending the investigation is over.

### Act II — L6: Suture Annex

**L6-S1 — Clinic.** Ansel's breathing worsened. Sol obtains a nurse's help for him and asks about her own fitting. [Optional medical pickup heals Sol; no transferable medicine system. A short pressure-plate route opens the service records alcove; a spare weight can substitute for a graft. No new service ticket.]

THESSALY: I can send someone down. Has he been out in this weather?

SOL: Since yesterday. I want to see my fitting record.

**L6-S2 — Record.** [The treatment chart gives the fire date and a batch number; a register in the same alcove identifies the Pier Nine programme. K10/K11. No vial animation, cold-store detour or staged fight.]

SOL: You used this on me?

THESSALY: You'd lost all four limbs. The grafts were failing. We had one dose left.

SOL: Who had the others?

THESSALY: The names will be in the transfer annex.

SOL: Did they agree to it?

THESSALY: They were on the ward roll. I can't give you a better answer than that.

He asks to examine a new limb. She refuses. He still calls the nurse. Sol leaves through the service route, avoiding an ordinary guard if necessary. Her regeneration is unchanged apart from the evidence-protection refusal in RF-12.

### L7: The Drowned Pumps

**L7-S1 — Flood cycle.** [An operator warns of a rising channel. Sol takes a Freight job to push a loose valve weight to its marked place. Certify; wait for the safe window. Ansel and Wren stay on the dry landing. No second mandatory escort.]

OPERATOR: After the second bell. First one's for the pump.

**L7-S2 — Notice.** Wren brings the sale notice to Sol while the pump resets. [Inspect it and the duplicate roll together; K12/K13.]

WREN: See the north yard? Four families are still using it. They fence it when the sale goes through.

SOL: On the old clearance?

WREN: Same number. Ilka was on that roll. My niece keeps asking me for the certificate.

SOL: I'll need the original.

WREN: The cooperative has an accession number. Don't lose it.

[Cross the final safe window; no fight with the operator. They agree to meet at the archive counter. Wren will bring Ansel when the nurse has cleared him to travel; their later arrival is authored, not a following mechanic.]

### L8: Counting House Hall

**L8-S1 — Ordinary office.** [Quiet section. A clerk resolves a double pledge for a customer as Sol waits. Show useful service, not a speech about order. Hale's summons admits Sol.]

HALE: Your number is still current. Is the signature yours?

SOL: Yes. Did your office have the occupancy annex?

HALE: We received a clinical-use flag.

SOL: And the clearance said empty.

HALE: You signed it. I can't correct that for you.

SOL: I want the original annex.

HALE: Archive. Give the clerk the accession number.

He slides the settlement across the desk; she leaves it there.

**L8-S2 — Dispatch.** Rook is at the archive stair. The Concern's current dispatch specifies delivery to the clinic, not the hearing. She checks it against the original writ. An ordinary guard waits for her order.

ROOK: This doesn't authorize transport to your clinic. Who signed the change?

GUARD: Came through the Concern.

ROOK: Send it back. I'm logging it as refused.

[She opens the ordinary witness route, not a held property gate. Sol reaches the stair; no Deposit task or second boss. K14. Rook's refusal protects her from personal responsibility for an unauthorized transfer and costs her the expected collection.]

### L9: Vault

**L9-S1 — Records.** [Clerk checks accession and current licence. On a request for the Concern's programme folio, archive procedure requires notifying the Concern as programme holder; the clerk sends that notice without blocking Sol's authorized access or asking the Concern's permission. It accounts for Thessaly's arrival in L9-S2, not a new tracking system.]

CLERK: Requests for the programme's folio are notified to the Concern. Your licence still permits the copy.

[Short archive traversal with a weight plate and separate movable block. At the reader, accept Witnessed Act `t-witness-vault` to test the archive reader's timestamp clock, the clock that stamped the vault folio entries. Reuse the existing timed record-and-strike pattern: start the timer, hit the marked target with a tally weight, then certify. Compare the reader's stamped elapsed interval with the measured interval under the authored tolerance in content data, the same kind of parameter used by L3's Witnessed Act. No cross-document matching minigame, new service family or new mechanic.]

[Passing and saving the equipment certification supports the accuracy of the archive's 02:13 clearance-filing and 02:24 emergency-open entries and their eleven-minute interval, matching the L4 plate and L9 release log. The receipt identifies the clock test, measured and stamped intervals, tolerance and result. It certifies the equipment only, not the truth of the old empty-site clearance, the validity of the signature or consent, or the fire's cause. A failed timed test uses the retained reset/retry path, not an invented historical conclusion. Clerk permits copying after certification.]

CLERK: The clock checks within tolerance. Eleven minutes between those entries. That doesn't tell us whether the lot was empty.

**L9-S2 — Compare.** Ansel arrives with Wren through the ordinary archive entrance; the clerk admits him as a witness with Sol. Wren waits at the outer counter. [One inspection screen with three runtime documents: occupancy annex received before clearance, signed empty-site clearance, emergency instruction/release log. Each has a readable timestamp or clause. Highlight fields only on inspection, not the conclusion. Inquiry note: ignition undetermined. The saved clock-test receipt supports timestamp accuracy, not the truth of the clearance's contents. K15/K16.]

CLERK: There's the received stamp. Hale's initials. The field copy didn't have that annex.

SOL: Can I take a duplicate?

CLERK: Yes. Leave the originals in the tray.

[Thessaly arrives in response to the procedural notice to the Concern and requests that the clinical names be omitted from her copy. He says the programme is confidential. The clerk refuses to alter an authorized duplicate. Thessaly leaves without confessing.]

THESSALY: You know what that treatment did for you.

SOL: I know what happened after it.

**L9-S3 — Declaration.** [The knock returns in Sol's perception, with the same caption treatment. No flashback. Ansel reads his duplicate against the original.]

ANSEL: That's my handwriting. They told me to put the ward number in the consent column. I did.

SOL: I heard people behind the gate. The office said the last transport had left. I signed.

ANSEL: Why didn't you open it?

SOL: They'd already warned me about my licence. I kept waiting for the office. I pulled it eleven minutes later. I could have done it sooner.

He gives her the declaration sheet.

[The player completes a normal safe interaction to attach a signed declaration. It is not a skill check or invented service family. K17. Sol has all required evidence; a committed checkpoint or replay-safe anchor precedes the final route.]

### L10: Closing Seal

**L10-S1 — Security lane.** [Short return through a reused hall/shaft. Wren and Ansel wait at a safe door, Rook accompanies them after logging the refused dispatch; their placement is authored, not NPC following outside Passage. The ordinary public counter has closed for settlement, but the witness desk still accepts disputes until close. A custody security interlock blocks the service lane under the unresolved appearance claim. Its restraint assembly is designed to immobilize a detainee until a bailiff arrives; it has no independent judgment. Hale refuses to authorize release before the hearing. Rook cannot cancel it from her post. Sol has to verify her declaration at the witness desk; a messenger cannot file it for her. No global ticking fail timer.]

ROOK: The witness desk's still open. I can't release this lock from here.

SOL: Keep them back.

**L10-S2 — Interlock.** [Fight the powered physical restraint equipment, not Hale. Its marked control zone and maintenance housing form the second three-phase encounter. At zero health, stop it and commit the victory; the lane opens mechanically. No active property Seal Hold is overridden and no evidence is filed by damaging hardware. The separate public terminal remains intact. Damage may be dealt with later; it does not invalidate a filing.]

**L10-S3 — Counter.** [One short conversation and a hold. The clerk receives the copies and declaration. Wren has a second set; Ansel confirms the roll; Rook witnesses the present filing, not the historic fire. Hale cannot quietly return or destroy the submission while multiple people hold the copies, and the rule requires a stay. He registers it without confessing.]

CLERK: Both documents under your name?

SOL: Yes.

HALE: Your licence will go for review.

SOL: Where do I sign?

[Closing terminal; wait for commit.]

> DISPUTE REGISTERED. Pier Nine transfer stayed pending inquiry. Prior clearance retained. Filing witness: Sol Varga. Licence review referred. Duplicate issued to the cooperative.

Wren takes her copy. Rook leaves for her report. At an ordinary counter, a worker waits with a worn graft strap.

WREN: You want a lift back?

SOL: No. Get him home.

[Sol pockets her receipt. End on a quiet wide screen; no explanation of the knock or regeneration, no epilogue promising justice. The sale is stayed, the original survives, the licence is under review, and all later liability remains open. End state is committed and rejects further campaign mutation as in the retained contract.]

## 6. Encounters and difficulty

Ordinary enemies are the retained melee/ranged kinds. One shared bailiff rig plus a coat/prop variant is sufficient for ordinary guards. Not every worker is an enemy. Avoidance is valid where the route permits it. Use existing hit, cover, recovery and distraction rules; no new detection or stamina system.

| Boss / phase | Telegraph and active attack | Recovery / transition |
|---|---|---|
| b-rook 1 | Marked hook sweep; Rook commits to the attack. | Strike after sweep. |
| b-rook 2 | Marked thrown tally/weight, locked target before release. | Strike after release; learn same projectile grammar as ordinary threats. |
| b-rook 3 | Physical restraint barrier with required marked relay; repeat supported sweep or throw. | Relay must be disabled by a verified existing target action before recovery exposes Rook. No claim that distraction alone cuts a relay. |
| b-interlock 1 | Powered restraint sweeps or marked floor barrier, modeled with an existing attack kind. | Strike exposed maintenance housing. |
| b-interlock 2 | Existing ranged/zone attack plus marked required relay. | Disable relay using verified target interaction; then recovery damage. |
| b-interlock 3 | Alternate the two learned attacks; no extra minigame or deadline. | Recovery damage to housing; stop assembly at zero HP. |

Exact phase thresholds, HP, durations, damage, trajectories, relay requirements and arena geometry follow tested source support and balance. Three phases in each boss; protected except exposed recovery; threshold ends current attack; pending state freezes; no victory until save acknowledges. Refill in or before safe arena space. Ansel and other noncombatants remain outside. Rook's defeat is incapacitation; interlock's target is equipment. Use the same machinery pieces for the second encounter as ordinary gate/relay props. If source stages cannot bind an equipment target or optional prerequisites, implement the smallest data binding change in proxy before art. Do not solve an incompatibility by inventing a third boss or replacing the machine with Hale.

## 7. Director's bible

**Look:** flat, graphic, industrial side-view noir. Four main value bands (ink, shade, mid, light); cold blue-green water and slate, amber lamps, muted brass and off-white paper. Reserve saturated orange-red for mandatory danger indicators; blood is darker and small. Foreground never hides collision edges or the player. Strong silhouettes, large simple forms, a few material wear marks, no film-grain/filter stack or gratuitous glow. Motivate light with visible windows, work lamps and overhead fixtures. Registry rooms use rectangular repetition; the quay and loft are irregular. The clinic is pale and evenly lit, not ominously black. This is a low-cost design, not a film simulation.

Use a side-view follow camera, readable lead space and the same scene scale for connected rooms. Back plane carries silhouettes of architecture; play plane has clear collision edges; props and characters are separate; UI and warning markers on top. Fixed short inserts are overlays on the same playfield, never additional full illustrations. No custom portrait cutscenes; use in-world actors and short text. The game makes the same location look different through framing, light and who stands where, not through a new background for every line. Quiet frames do not need a clue or a symbol. Art references are formal methods (hard-edged contrast, spatial tension, repetition and controlled disclosure), not a director's name inside a prompt.

The old gate remains shut in every frame. The emergency release housing is an ordinary missing control. The maintenance grille is visually separate. Hale is an ordinary human; weather obeys buildings, not him. The two subjective knocks have no visible origin or supernatural graphic. Regrowth is shown by the held action, the returned part and the cleared loose object when RF-12 permits it; a refused channel shows its reason and preserves the evidence limb. No invented graft diagram confirms the mechanism. Props and cards communicate evidence without baked-in lettering.

### Character anchors

| Character | Readable form and invariant |
|---|---|
| Sol | Short dark work coat, cropped dark hair, sturdy adult build, open shoulder/hip collars. Practical boots. Symmetric costume; keep logical left/right socket identity when facing flips. Older brass dull, regrown brass brighter via runtime material/tint. Open collars are fitted graft sockets, not natural amputations in progress. |
| Wren | Practical rolled sleeve on right, left sleeve pinned empty, work apron and chalk pencil. Stands with weight forward. Never mirror the missing side. |
| Rook | Black oilskin, cap, strong stance, hook, pale left graft leg; right leg dark. Left leg stays left; hook and arm as separate pieces. |
| Hale | Dark tailored coat, off-white cuffs, narrow shoulders, brass ring. No ceremonial mask, weapon, combat animation or supernatural dry aura. |
| Thessaly | Ordinary grey coat and cream apron, round spectacles; understated clean tools. No sinister glowing lens. |
| Ansel | Oversized worn coat, thin elderly build, hearing horn on cord, worn boots. Slow gait; visible upright and incapacitated states. |

### Directed sequence (one shared screen system)

| Level / scene | Composition, movement and sound | Interactive / insert |
|---|---|---|
| L1-S1–S3 | Low quay horizon and lantern reflections; readable gantry rail; small terminal lit by slatted window. Rook far above at exit. | Detach/replace tutorial, crate/zone, receipt card. |
| L2-S1–S3 | Stair diagonal and landings; Rook's pale leg briefly catches light; receiver at far side of gap. Bell warns of cart. | Writ card, hoist-office work order on existing terminal, deposit arc, fee receipt, ordinary guard and cart, rebloom after save. |
| L3-S1–S3 | Cutaway loft, workbench, one stove lamp; Wren and Ansel in same space, no close-up art. Raid interrupts work. | Timed target, list/receipt, cellar latch held by Sol while Ansel exits off-screen; no following. |
| L4-S1–S2 | Large dead freight gate against a low pair of figures. Insert plate and red-edged housing. Hold frame at first knock. Scroll round wall to independent grille; water below safe ledges. | Plate insert, caption, separate plate and grille, Passage escort/refuge. |
| L5-S1–S3 | Reuse stair kit under taller façade; settlement card in safe alcove. Clear horizontal arena. Rook lowers into sitting pose after defeat. | Offer, Rook's premium-payment line, hook/relay, passage terminal and receipt. |
| L6-S1–S2 | Pale clinic, flat light; ordinary patient/bench implied by props; chart alcove beside service route. | Pickup, pressure plate, chart and register card; no extra room. |
| L7-S1–S2 | Vertical pump wall, broken reflections, staff marks. Bell precedes lethal edge. Reading at dry landing. | Valve weight, freight terminal, sale notice/roll card. |
| L8-S1–S2 | Ordered desks, one clerk at useful work. Hale at same standard counter. Rook compares papers beside stair. | Short interview, dispatch insert, normal witness door. |
| L9-S1–S3 | Narrow archive stacks; blank shelf geometry and readable plate. Hold game at document reader; subjectivity conveyed by caption and Sol's turn, no source shown. | Procedural notice line, weight/target, timed reader-clock proof and receipt, three-field document overlay, declaration hold. |
| L10-S1–S3 | Reuse hall and stair; restraint housing and relay clearly separate from final counter. Quiet after equipment stops, people enter the same frame. | Three-phase machine, final terminal, closing receipt and exit. |

The owner decision adopted in §13 makes the mockup a layout and colour proof with separately produced runtime assets, never a sliceable runtime scene. L1 mockup approved first; for later zones use approved background, terrain and props to assemble an actual proxy screenshot, then adjust. No mandatory batch of ten separate full scene renders. Inspect at final target size and in motion before expanding.

## 8. Sound, interface and accessibility

No voice acting or original orchestral score. One restrained, licensed/generated ambient musical bed (optional), three environmental loops (quay/water, interior machinery, pumps), and a compact shared set of action cues. Prefer silence during dialogue and the knock; do not announce a clue with horror music. Use mixer groups master, music and SFX; captions and graphic warnings remain with audio muted. Reuse cues with modest level/pitch variation only where semantic timing stays legible.

| Cue family | Trigger / content |
|---|---|
| amb-quay / amb-interior / amb-pumps | Wind, water and working metal; distinct but low-volume loops. Clinic can use quiet interior without pump layer. |
| music-bed | Optional unobtrusive loop, fades during reading and final quiet; omit if no suitable licensed recording. |
| sfx-step | Ground contact, metal/wood variants; silence in air. |
| sfx-motion | Jump/landing/evade accents; never mask warning. |
| sfx-limb | Remove, reattach, rebloom; short mechanical/tissue accents, not a long cinematic effect. |
| sfx-hit | Telegraph, impact, hurt, ordinary guard recovery; distinct lethal warning. |
| sfx-throw | Launch, impact, receptor latch, refill; reuse object clang. |
| sfx-gate | Mechanical latch, cart/pump warning bell, barrier and relay. |
| sfx-service | Accept/refuse, pending and confirmed stamp; distinct failed save. |
| sfx-knock | One knock, pause, two knocks. Exactly the same short dry pattern at L4/L9; no directional claim or reverb that implies an entity behind the gate. |

UI is runtime-drawn: top health, four socket states and five tally pips; selected socket and current action; compact interact prompt/progress; reason for refusal; bottom two-to-three-line dialogue; evidence card opens in safe paused state or safe inspection; menu for controls, settings, resume/restart and quit. Avoid mandatory mouse actions in the middle of platforming. Use the same receipt template for all documents, including the L2 work order/fee and L9 clock-test fields. English locale strings and glyphs are runtime; no baked typography. No custom item inventory screen. RF-12 maps the published rejection code to “Save the proof before regenerating.” at either channel boundary; neither sound nor colour alone conveys the refusal.

| State | Visible marker (not color alone) |
|---|---|
| Telegraph / active | Dashed outline / solid hatched region. |
| Protected / exposed boss | Closed / open bracket; required relay marked square with ring. |
| Lethal tide | Hatched edge and rising staff marks, visibly pulsing before danger. |
| Interact / refusal / refuge | Ring with hold arc / cross and short reason / dotted safe boundary. |
| Projectile / impact | Dotted trajectory, distinct endpoint by kind. |
| Distraction immunity | Hollow hexagon/bar until source immunity expires. |
| Pending / failure / saved | Static progress/status distinct from accepted receipt; error offers supported recovery. |

Captions for meaningful sound (especially subjective knock, cart/pump bell) are default-on and identify the perceiver when necessary. No mandatory audio-only or color-only clue. Support reduced flash, shake and motion; readable text size and contrast at smallest supported window; pause or safe read zone for all documents. Expose existing control bindings and input device support only after engine confirmation. Do not promise accessibility features not implemented.

## 9. Art inventory and generation brief

This retains the compact catalogue in place of the large Revision 2 catalogue. Asset IDs are stable where the deliverable still has the same purpose. New rig parts have new IDs; retired IDs must be removed from bindings before production. All entries are planned `new` outputs; none is a verified existing file. Reuse in this section means reuse of one planned output across levels, not reuse of unverified old art.

### 9.1 Common art and execution contract

The table below is both inventory and image job schedule. The 59 rows specify 54 candidate runtime images and five reference-only images. Each row has one output `<asset_id>.png`, job ID `j-<asset_id>`, role, dependency and a concrete visual brief. The executor builds its self-contained English prompt from the following common clause plus the row's description; use only the actual approved dependency images with the stated reference role. A dependency on the initial concept is a style/layout reference, not an instruction to copy characters or geometry. All other dependencies are identity, construction or material references as indicated. No reference is available until accepted. `-` denotes no reference. No job exceeds 4,000 prompt characters.

**Common clause:** Original industrial neo-noir 2D game art, strict side-view orthographic staging, large flat value masses, hard motivated upper light, restrained slate/teal/brass/amber/off-white palette, readable silhouette and restrained wear. Dark back planes; clearer play-plane edges. No unrelated symbols, labels, legibility overlays, pseudo-text, excessive texture, bloom, lens effects, or imitation of a named work. Keep enough resolution for later pixel conversion. For isolated pieces: one complete object, neutral separable or transparent background, generous safe margin, no cast shadow onto an unrelated floor; do not claim true alpha from appearance. For clean backgrounds: wide landscape canvas, no actors, removable or moving props, hazard markers, dynamic water/rain, readable text or UI; preserve clear playfield space. For character parts: match the accepted identity, proportion and orientation anchor precisely, show full contour and joint; do not draw other body parts. Fixed technical pixel dimensions, pivots, collision boxes and atlas rectangles are determined in the prototype, not fabricated by the generator.

Codes: `REF` reference only; `BG` clean backdrop; `TR` terrain piece; `CH` full-body sprite or reference anchor; `RIG` independent part; `PR` prop or interactive item; `CL` clue insert. `REF` and character anchors used only as references are never packed into runtime. All runtime objects are isolated except BG; reference-only concept uses a full screen. Aspect follows measured viewport for BG, object silhouette for others. A row is complete only after visual review and measured file checks in §10. For strict identity use reference-based editing; if segmentation cannot recover an occluded contour, regenerate just that part. No multi-item sheets in the first batch. Use separate jobs rather than guessing that a flattened concept has layers.

### 9.2 Backgrounds and ground

| Asset ID | Role / dependency | Image brief and use |
|---|---|---|
| `concept-quay-l1` | REF / - | Landscape concept screen: industrial quay at dusk, one amber lamp, cold water, dark overhead gantry, clear horizontal deck, small neutral-scale dock-worker silhouette and simple console for scale only; reserve bottom/top interface space. Establish light, scale and value order. L1 approval anchor, not runtime. |
| `bg-quay-back` | BG / `concept-quay-l1` layout | Clean distant gantries, warehouse silhouettes, lanterns and estuary horizon. No workers, deck collision edges or moving water. L1. |
| `bg-stairs-back` | BG / `concept-quay-l1` style | Tall terraces and upper Registry façade, strong rising diagonal behind playable landings, sparse lit windows. No movable cart or gate. L2/L5. |
| `bg-loft-back` | BG / `concept-quay-l1` style | Cutaway timber relief workshop with low stove, beams and cellar masonry; irregular warm light. Blank surfaces for list overlay. L3. |
| `bg-pier-back` | BG / `concept-quay-l1` style | Closed clinic ruins, dark brick and ash, cold sky; scorched surfaces with no identifiable ignition point. Leave room for two independent gates around the wall. L4. |
| `bg-annex-ward-back` | BG / `concept-quay-l1` style | Quiet clinic cutaway, pale green tile, cream plaster, even overhead light, blank alcove. No patients, record lettering or locked doors baked in. L6. |
| `bg-pumps-back` | BG / `bg-pier-back` material | Tall tidal pump hall, fixed pipes and machinery silhouette, amber lamps, dry landing and channel space; no dynamic water, wheel animation or moving weights. L7. |
| `bg-hall-back` | BG / `bg-stairs-back` material | Ordered institutional hall, columns and rectangular windows, cool stone and warm brass, space for independent desks and machinery. L8/L10. |
| `bg-vault-back` | BG / `bg-hall-back` material | Narrow archive stacks, pale label-free folders, cold work lamp; empty central path and reader space. L9. |
| `terrain-quay` | TR / `bg-quay-back` material | Horizontal modular industrial deck piece, clear top edge, iron ribs and flat side; consistent tile ends. L1. |
| `terrain-stairs` | TR / `bg-stairs-back` material | One modular stair/landing block with clean flat walkable top and readable risers, aligned side projection. L2/L5/L8/L10. |
| `terrain-loft` | TR / `bg-loft-back` material | One thick wooden floor/beam section, readable horizontal top, tileable ends. L3. |
| `terrain-pier` | TR / `bg-pier-back` material | One weathered masonry ledge tile, clear edge; no water. L4/L7. |
| `terrain-hall` | TR / `bg-hall-back` material | One plain stone/metal floor tile with flat walkable top; use runtime tint where needed for clinic/archive. L6/L8/L9/L10. |
| `terrain-dropthrough` | TR / `terrain-quay` material | Thin open metal grate platform, visible underside and contrasting top edge; distinguish from solid ledge in grey scale. Reuse throughout. |

### 9.3 Characters and rigs

The reference for a moving character is one approved full-body neutral side pose. Sol, Rook and the ordinary guard use simple articulated sprites, not dozens of independently generated walk/attack pictures. Ansel uses a torso and two leg instances for follow/walk during Passage only, with one down pose; other appearances use authored positions or off-screen transitions. Other adults remain in authored standing positions with a small idle transform; no animated portraits or lip-sync. A single shared worker sprite plays dock and pump operators in separate levels; one clerk sprite serves all counters. Avoid duplicate silhouettes in the same scene. Reference-only anchors stay outside runtime; CH rows are both identity references and candidate runtime sprites.

| Asset ID | Role / dependency | Image brief and use |
|---|---|---|
| `char-sol-sheet` | REF / `concept-quay-l1` style | Full neutral side pose, Sol per §7: short symmetrical work coat, cropped dark hair, sturdy adult, four distinct brass graft collars, practical boots, no tools. Show complete body, consistent anatomy and joint positions. |
| `char-sol-core` | RIG / `char-sol-sheet` identity | Head/torso/coat and four open collar housings only, empty sockets clearly readable; exact anchor proportions, complete contours under attachments. |
| `char-sol-arm-tarnished` | RIG / `char-sol-sheet` identity | One full fitted arm with dark work sleeve, dull brass proximal fitting, hand visible. Straight neutral pose; usable attached and as separate loose object. No torso. |
| `char-sol-leg-tarnished` | RIG / `char-sol-sheet` identity | One full fitted trouser leg and boot, brass hip attachment, complete straight neutral side contour. No torso. |
| `char-rook-sheet` | REF / `char-sol-sheet` scale | Full side neutral pose, sturdy captain in black oilskin and cap; pale LEFT graft leg, dark right leg, right-hand hook held low; asymmetry explicit. |
| `char-rook-core` | RIG / `char-rook-sheet` identity | Head and oilskin torso, no arms or legs; preserve cap, broad shoulders, complete covered joint edges. |
| `char-rook-arm` | RIG / `char-rook-sheet` identity | One oilskin-covered arm/hand, neutral pose, clear joint and grip, no hook. |
| `char-rook-leg-pale` | RIG / `char-rook-sheet` identity | Pale left graft leg and boot, neutral full contour, distinct value. |
| `char-rook-leg-dark` | RIG / `char-rook-sheet` identity | Dark right graft leg and boot, same scale, no mirror of pale finish. |
| `prop-rook-hook` | PR / `char-rook-sheet` shape | Single blunt industrial repossession/restraint hook with short handle and readable curved head, no hands. |
| `char-bailiff-set` | REF / `char-rook-sheet` scale | Full side neutral ordinary guard, squat simple work uniform and cap, lower visual authority than captain, no distinctive pale graft or hook. |
| `char-bailiff-core` | RIG / `char-bailiff-set` identity | Guard head and torso without limbs, joint contours covered. |
| `char-bailiff-arm` | RIG / `char-bailiff-set` identity | Uniform sleeve and complete hand, neutral pose. |
| `char-bailiff-leg` | RIG / `char-bailiff-set` identity | Uniform trouser leg and boot, complete neutral side pose. |
| `char-ansel-sheet` | REF / `char-sol-sheet` scale | Elderly thin man in worn large coat, hearing horn on cord, worn boots, stooped but standing; full side pose. |
| `char-ansel-core` | RIG / `char-ansel-sheet` identity | Head, arms, horn and coat as one sprite with separate lower-leg joints; keep coat silhouette. |
| `char-ansel-leg` | RIG / `char-ansel-sheet` identity | One lower trouser leg and worn boot, neutral pose, overlap safely under coat hem. |
| `char-ansel-down` | CH / `char-ansel-sheet` identity | Same elderly man lying incapacitated on side, no blood spectacle, horn attached, entire silhouette visible. |
| `char-wren-sheet` | CH / `char-sol-sheet` scale | Wren in work apron, left sleeve pinned empty, right forearm wrapped, chalk pencil, full neutral side pose facing right. Standing sprite and identity anchor. Never flip missing side. |
| `char-hale-sheet` | CH / `char-sol-sheet` scale | Hale, narrow adult in dark tailored coat, off-white cuffs and plain ring, full neutral side stance. No weapon, ceremonial costume or combat pose. |
| `char-thessaly-sheet` | CH / `char-sol-sheet` scale | Older surgeon, grey coat, cream apron, round spectacles; full side stance, no syringe or sinister glowing effect. |
| `char-quay-worker` | CH / `char-sol-sheet` scale | Ordinary laborer with plain cap, worn jacket, sturdy boots; neutral full side stance. Same sprite for worker and pump operator, optionally recolor coat. |
| `char-hall-clerk` | CH / `char-hale-sheet` scale | Ordinary clerk, rumpled shirt, dark vest, rolled sleeve, simple spectacles, neutral full side pose; different silhouette from Hale. |

**Rig and state coverage:** Define pivot and socket coordinates on the accepted parts, using engine measurements. Sol has 4 independent logical socket bits (16 combinations); draw the appropriate part at each joint, not 16 separate artworks. Distinguish near/far limbs by small layer offset/value, not by changing the physical socket. Preserve left/right state when turning. Apply brighter brass material tint to regenerated parts; use the same art for loose, carried and thrown limb. Do not duplicate every pose by limb count. Rook's pale leg follows her actual left socket on both facings. NPCs with asymmetry stay in a directed fixed facing unless correct rig support exists. Interpolate only visual joint transforms within the committed simulation state; do not interpolate action or projectile simulation state. Prototype a symmetric body and actual readability before ordering all poses.

| State family | Required visual treatment |
|---|---|
| Sol idle, run, one-leg hop, no-leg ground motion, jump/fall, drop-through, evade | Keyed torso pitch/limb joint poses; no-leg low pose must not float; support only legal actions. Evade cue uses actual immunity interval. |
| Melee, throw | Distinct windup, active, recovery transforms; two/one/no-arm melee variants; no throw with zero arms. Carried/airborne part follows committed ownership/state. |
| Hold, remove/replace/regrow, hurt, death | Stationary pose/progress, exact socket transition at commit, small code dust/pain effect, clear hurt and down pose; no visual part returns before source state. RF-12 refusal preserves the held evidence limb and shows the reason. |
| Guard, Rook | Idle/patrol, telegraph, attack, recovery, hurt/down; ordinary distraction/immune states; Rook hook aligned to grip and attack arc. |
| Ansel | Slow follow only during an active Passage attempt, wait, down, recover/refuge; no unsupported climb or combat animation. L3 cellar exit is off-screen, not a following animation. |

Procedural poses are a production choice, not a proven engine feature. Confirm acceptable silhouette and hit/action synchronization in L1 before dependent rig variants. If articulation looks poor, use reference-edited single poses for the few failed actions; do not order full-frame combinations by default.

### 9.4 Props and interactives

| Asset ID | Role / dependency | Image brief and use |
|---|---|---|
| `item-console-registry` | PR / `bg-quay-back` material | Single standing electromechanical job console, brass edge, blank face and short lever; readable silhouette, no lettering. Reuse all job accepts. |
| `item-terminal-seal` | PR / `item-console-registry` material | Separate squat certification reader with blank receipt slot; same hardware family, no printed text or glow. Reuse for regular and closing terminals. |
| `item-crate-sealed` | PR / `bg-quay-back` material | Heavy closed wooden freight crate, brass strap, flat base, complete side contour, no marking text. L1. |
| `item-weight-block` | PR / `terrain-pier` material | Low, heavy metal block with two grips, flat base; distinguish from collectible. Use as spare plate weight and pump valve weight. |
| `item-weight-plate` | PR / `terrain-quay` material | Low rectangular pressure plate with raised top and separate visible lower edge; translate top slightly for loaded state. Reuse L3/L4/L5/L6/L9. |
| `item-offering-niche` | PR / `item-console-registry` material | Open receiving cradle with broad funnel and flat base for a graft, no limb, label or ritual icon. L2. Its existing contact accepts a graft collar as the continuity-test load; work-order explanation is runtime text, not a new prop. |
| `item-switch` | PR / `item-console-registry` material | Small wall switch, lever angle readable, no text; rotate lever or change state marker in code. L2 and latch controls. |
| `item-tally-chest` | PR / `bg-quay-back` material | Open low metal chest with simple lead weights fixed inside as stock indication, no individual collectible spill. Refill station. |
| `item-tally-projectile` | PR / `item-tally-chest` shape | Single short stamped lead weight, bold silhouette, blank stamp, no text. Thrown/refill pickup/guard ranged weight. |
| `item-target-marked` | PR / `item-console-registry` material | Broad mechanical target plate, square outer frame and recessed impact pad, no baked danger/aim overlay. L3/L9. |
| `item-gate-toll` | PR / `terrain-quay` material | Ordinary rail barrier on hinge, isolated bar; code pivots between closed/open. L1 and ordinary barriers. |
| `item-gate-service-pier` | PR / `bg-pier-back` material | Low independent iron maintenance grille, one movable vertical leaf, full boundary. Code translates it open; reuse cellar/tide/refuge/ordinary door variants without changing collision. Not the historical gate. |
| `item-gate-pier` | PR / `bg-pier-back` material | Large permanently boarded freight gate, rust, bolted panels; no opening state or aperture. L4 only. |
| `clue-lock-plate-insert` | CL / `item-gate-pier` material | Plain rectangular brass service log plate, recessed fields, corrosion outside fields, no letters or numbers. Scale for gameplay plate and readable runtime card. L4. |
| `prop-emergency-release` | PR / `item-gate-pier` material | Small cast-iron housing with empty lever socket, four bolts, fragment of faded red enamel. No lever, hand, glow or explanation. L4. |
| `item-relay` | PR / `item-console-registry` material | Boxy electrical relay with exposed switch recess and large clear silhouette; runtime state marker, no baked glow. L5/L10. |
| `item-pickup-medical` | PR / `bg-annex-ward-back` material | Small closed cream first-aid case with simple contrasting band, no legible text; distinct from tally stock. |
| `item-rail-cart` | PR / `terrain-stairs` material | Compact side-view freight trolley with wheels, low metal cargo tray, no worker, no cargo that changes. Translate along marked rail in L2 only if proxy confirms supported movement; otherwise static setpiece beside timed crossing. |
| `prop-counter` | PR / `bg-hall-back` material | Plain narrow wooden/brass counter with blank work surface; no paper lettering, actors or movable objects. Reuse L1/L6/L8/L9/L10. |
| `item-seal-panel` | PR / `item-relay` material | Fixed powered restraint assembly base and exposed maintenance housing, industrial rectangular form, simple bolts and grille; no humanoid face or attack effects. L10. |
| `item-interlock-arm` | PR / `item-seal-panel` shape | One hinged restraint arm/bar with visible round pivot, fully isolated, no base or impact glow. Rotate/translate in L10 for supported sweep/barrier. |

All documents besides the brass plate use the same code-drawn off-white card: header, 2–5 readable fields and optional neutral inspect highlights. The sale notice, roll, writ, offer, chart, batch register, annex, log, declaration and closing receipt have no separate image jobs. L2's work order/fee receipt and L9's clock-test receipt use that same template and existing hardware; do not add a commissioner sprite, clock sprite or document image job. Render localizable strings from reviewed English source text. Runtime FX: sparse rain, water edge/reflections, floor grit mark, hit/pain shapes, dust, lock/relay state and all warning markers, with static reduced-motion alternatives. No additional foreground, facade disc, portrait, title illustration, menu texture or animated environment asset is necessary. A prop whose apparent state is a translation, rotation, tint or overlay uses the same validated file and measured state transform.

### 9.5 Composition bindings

`S` = Sol rig; `G` = guard rig; `A` = Ansel rig/down state; `R` = Rook rig; `C` = clerk; `W` = Wren; `H` = Hale; `T` = Thessaly; `P` = worker. Each includes its required parts from §9.3. All gameplay uses `S`; shared health/throw/receipt assets are loaded only when present. Backdrop → terrain → static props → interactive props → character/loose limbs/projectiles → FX/warnings → runtime UI. A clue insert is rendered above the paused/safe screen; it is not baked into the background. The following map is authoritative for runtime bindings; object positions, collision and pivots are authored/measured by the team.

| Level | Background and terrain | Actors | Scene-specific props and states |
|---|---|---|---|
| L1 | `bg-quay-back`, `terrain-quay`, `terrain-dropthrough` | S, P, C, G, R (distant) | crate, console, terminal, toll bar; optional medical pickup. |
| L2 | `bg-stairs-back`, `terrain-stairs`, `terrain-dropthrough` | S, R, G | console/receiver terminal with hoist-office work order, terminal/fee receipt, receiving cradle, switch, rail cart. |
| L3 | `bg-loft-back`, `terrain-loft`, `terrain-dropthrough` | S, W, A, G | tally chest/weight, console, target, terminal, weight block/plate, service grille; A exits off-screen while S holds latch. |
| L4 | `bg-pier-back`, `terrain-pier` | S, A | historical gate, log plate, emergency housing; separate service grille, plate, console, terminal, tide/refuge overlays. |
| L5 | `bg-stairs-back`, `terrain-stairs`, `terrain-dropthrough` | S, A, W, R, G, C | counter, chest/weight, medical pickup, relay, service grille, plate, console, terminal. |
| L6 | `bg-annex-ward-back`, `terrain-hall` | S, T, C, G (optional) | counter, medical pickup, weight block/plate, service grille. |
| L7 | `bg-pumps-back`, `terrain-pier`, `terrain-dropthrough` | S, P, W, A | console, valve weight (shared block), terminal, water overlays. |
| L8 | `bg-hall-back`, `terrain-hall`, `terrain-stairs`, `terrain-dropthrough` | S, H, C, R, G | counter, ordinary service grille; dispatch card. |
| L9 | `bg-vault-back`, `terrain-hall`, `terrain-dropthrough` | S, C, T, A, W (outer counter) | weight block/plate, grille, console, target, terminal/reader-clock proof, chest/weight, counter; notice and certification are runtime text. |
| L10 | `bg-hall-back`, `terrain-hall`, `terrain-stairs`, `terrain-dropthrough` | S, R, H, W, A, C | chest/weight, medical pickup, restraint base/arm, relay, grille, counter, terminal. |

The unambiguous object aliases in this map refer to the named rows in §9.4 (receiving cradle = `item-offering-niche`, valve weight = `item-weight-block`, log plate = `clue-lock-plate-insert`, restraint base/arm = `item-seal-panel` / `item-interlock-arm`). Tally stock, floor marks and shared limb sprites are used wherever the corresponding simulation action is possible. No boss asset is needed for an ordinary worker or Hale. Every listed generated output serves an approved scene, shared state or reference dependency. Unused art should be removed, not generated for catalogue completeness.

## 10. Art release and inspection

1. Approve revised story and first-level layout. Build L1 in proxy art with real input and persistence. Confirm display/pixel workflow and rig design.
2. Produce `concept-quay-l1` and `char-sol-sheet`. Director checks value, scale, silhouette and scene mood on actual images. Approve both before their dependent jobs. The concept is a layout and colour proof; produce separate runtime files rather than slicing the mockup.
3. Produce the minimal L1 backgrounds, tiles, Sol parts and needed shared props/actors. For strict identity, use the approved image as actual reference. Test all 16 body masks and readable movement before expanding. Reject a pretty flattened render that cannot be separated. Use deterministic segmentation or isolated regeneration, not an assumed rectangular crop.
4. Release only subsequent level bundles after proxy geometry, interactions and encounter targets are proven. Generate shared files once; keep accepted anchors fixed. Reuse the hall for L10, stairs for L5, and the same prop files throughout. No additional full-frame concept for every dialogue beat.
5. For each candidate inspect contour, anatomy, joint alignment, silhouette, material/palette, state consistency, correct asymmetry, unobstructed interaction and disclosure. Compare at target display size and after the user's planned pixel conversion. Check actual file decode, MIME, dimensions/channels, alpha, clean edges on light/dark, clipping, measured pivot/socket/atlas data; pack only accepted individual files. Visual inspection is not a runtime test. If a candidate fails, change the relevant prompt/reference or processing method; after two unsuccessful targeted retries, stop and return to the artist. Do not publish a fake alpha, a drifted identity or a wrong state.
6. Record asset ID, version, path, SHA-256, dimensions, MIME, provenance, source licence/permission and acceptance. Keep rejected renders and reference-only canvases outside runtime. Export as PNG; audio format follows the confirmed importer. Use an actual licensed font and recording sources, with redistribution rights for a commercial game. Do not invent file paths, hashes or tool access before production.

The adopted image workflow uses an OpenAI image model with reference-image editing, selected from the newest available gpt-image model verified by the production run through the models endpoint. This document names no unverified model version or API response. Use the existing authorized credential; no new account, payment arrangement or terms acceptance is authorized. Runtime art is separately model-generated, not mockup slices or procedural proxy substitutes. File transport, actual access and successful generation must be verified by execution, not asserted here. Candidate acceptance combines the deterministic file checks above with model-assisted inspection against the visual checklist, recorded as such; do not claim human visual approval. Accepted sources, per-asset register shards, jobs and scale live under `art/accepted`, `art/register`, `art/jobs.json` and `art/spec.json`; sequential integration alone produces content exports and the manifest. Rejected renders stay outside the maintained deliverable. Audio uses original generated cues in the confirmed loader format; use the real Noto Sans font under its OFL with its notice bundled. The optional bed may be omitted if unsuitable. Access failures are execution blockers to final asset acceptance, not reasons to extend the design or claim proxy art is final. Text generation may assist later localization and small missing UI strings; it may not regenerate the screenplay independently.

## 11. Engineering handoff

The earlier audit reported one Go module, a native desktop runtime, fixed-step simulation, separate campaign/persistence/session/render/input/audio roles, a manifest generator and Linux x86-64 scope. It reported serialized persistence, profile lock and explicit recovery, fixed load-group lists, free-text objective matching and content constants inside simulation, three-phase boss data, and a check script that rewrites the manifest. Native startup might fail without final fonts. These findings are inherited; confirm on the consolidated head. The existing team's architecture and wiring rules govern implementation. No framework change is proposed.

| ID | Smallest required change | Dependency / acceptance |
|---|---|---|
| RF-01 | Replace old content-keyed geometry, interaction targets, attack parameters and identifiers with typed authored content. | Preserve source mechanic regression tests; verify equipment target in proxy. |
| RF-02 | Derive service order, optional boss prerequisites, two encounter boundaries, level completion and ending from validated content. | Keep one active ticket and exact snapshot acknowledgment. L5 Passage follows Rook, no automatic extra encounter. |
| RF-03 | Use typed objective/rejection/state keys and explicit asset binding, not free-text comparisons or concatenated asset names. | Session publishes existing semantic state; renderer does not decide game rules. |
| RF-04 | Move visible strings to the English locale catalogue (UI, controls, errors, captions, dialogue, documents, receipts). | English is the adopted source and shipped language; missing key fails content validation. Remove conflicting Russian catalogue content from the shipped product. |
| RF-05 | Declare shared/per-level asset load groups; validate references and omit retired IDs. | Scene map §9.5. |
| RF-06 | Split manifest generate from verify; reject missing final exports/invalid metadata in release, allow explicit proxy mode in dev. Check must not repair or rewrite the artifact it verifies. | Confirm generator/check behavior on merged base. |
| RF-07 | Only if baseline requires it, move supervision/lifecycle logic to existing program layer and keep entry point as composition root. | Not a prerequisite for artistic expansion if current runtime already passes. |
| RF-08–RF-11 | Keep platform/naming/report/import-direction concerns as ordinary engineering cleanup; require them only under existing guide or to resolve a verified blocker. | Do not expand a small game's critical path into unrelated refactoring. |
| RF-12 | At regeneration channel start and completion, refuse while an active attempt holds an evidence limb on a receiver or plate and its proof is not durably saved. Preserve limbs, loose state, generation and held evidence on refusal. Publish a typed stable reason code and visible English reason through the existing session/presentation boundary. | §2.2; cover both boundaries, receiver and plate, evidence-ready/pending/save failure, exact save acknowledgment and allowed non-evidence/post-save cases. Do not rely solely on a G0 check or silently clear evidence. Document the actual code identifier in implementation; no invented inherited field/API. |

**Data contract** (conceptual, not a new API): `level(id, order, sections, entry/exit, task_ids, optional_boss_id, prerequisites, load_group)`; `section(id, geometry, objects, links, safe_anchors, text_keys)`; `task(id, family, object_bindings, prerequisite_receipts, evidence_rule, receipt_key)`; `boss(id, target_binding, three_phases, relay, attack_params, prerequisite_receipts)`; `asset(id, role, file_record, load_groups, animation/socket_record)`; `text(key, locale, value, speaker/placeholders)`; `ending(id, closing_receipt, prerequisite_receipts, required_observations)`. Prefer existing types and loader. Lowercase kebab-case content IDs; source level/scene labels L1–L10/Ln-Sm are authoring references, not competing runtime IDs. Geometry and measured anchors belong to the level files, not image prompts. Following content must bind only to a Passage attempt; reject unsupported following elsewhere. L3-S3 is an authored off-screen departure while Sol holds the latch. L2's Deposit uses its existing receiver/switch proof and ties the hoist-office fee to the saved receipt. L9's Witnessed Act uses the existing timer/target proof with an authored tolerance comparing the reader-stamped elapsed interval to the measured interval, as L3 does; validate that parameter in content and expose the equipment-test result, never a certification that the old clearance was true. No fifth family or new service mechanic is introduced.

Required observations are local level conditions or compact durable flags, not a new quest framework. At each level exit, save the next level/checkpoint plus any required evidence before presenting completion. If the source supports only service snapshots, minimally extend that same transaction rather than fabricate a separate journal persistence path. On replay, a committed receipt stays committed; a noncommitted action may be replayed without duplication. L6 and L8 have no certified service; they require a replay-safe level completion checkpoint. The final declaration is a fixed context observation, never a fifth service family. Closing certification stores the dispute consequence and seals the existing ending state. No arbitrary mutation after end. Isolate new product profile/content version; never load or alter old product saves. Player-facing names, executable, window title and profile identify The Last Receipt; internal module/package names need not be renamed. Remove old institutions, 100-receipt counts, emergency batches and Hell, Ceremony and Tableau stages rather than renaming an incompatible catalogue.

Target Linux x86-64 and Steam distribution only; use the source's input and window constraints until independently verified. Earlier observation: 60 FPS target, minimum 1280×720 window; do not advertise unmeasured performance or other platforms. Target modest hardware, stable frame timing, simple layers and no realtime lighting. Establish actual reference machine, target art scale, font and measurement in L1. Keep final pixel conversion under owner's control; test it before committing dependent variants. No new backend service, accounts, telemetry requirement, online dependency or paid SDK needed for the game itself. Release packaging is a Linux x86-64 tarball containing executable, content, licences and launcher, plus credential-free Steam depot/app-build templates; no Steam publication, account setup or upload is performed.

**Delivery ownership:** `plan-engine` owns the corresponding playable scenes and campaign data and takes the story/mechanics decisions in this revision into the game. The exact shared L2 work-order wording remains open for coordination; preserve the fixed facts and reconcile the final line in both places. `release-packaging` uses this revised PDD as a source for tester documentation. `qualification` checks consistency between it and shipped game text, including L2's commissioner/payment, Rook's premium, notification procedure, timestamp evidence limits, English, RF-12 and Passage-only following. This document does not claim those implementation checks have run.

## 12. Build and acceptance

| Gate | Actual deliverable / pass condition |
|---|---|
| G0 baseline | Consolidated source identified on the designated base; read PR findings; real build, startup, mechanic tests and checks with required native dependencies. Record commands/results and deviations from §2, including RF-12 gaps to implement rather than assuming protection exists. No claim of passing before execution. |
| G1 story | Story and scope adopted under delegated owner authority as recorded in §13, subject to these corrections. Independent literary reviewer checks central chronology, motivation, evidence, voice and dramatic value; director checks stageability and playable constraints. Material defects return to writer. No need for repetitive reviews of unchanged minor text. Adoption does not claim those reviews occurred. |
| G2 L1 proxy | Full first-level run, detach/replace, Freight, pending/save, restart, readable K1 and normal exit. Actual playtime and controller feel checked. Approve body rig, scale, UI and first frame before mass art. |
| G3 Act I | L2–L5 in order; four task families, one-leg/one-arm minimum routes, Rook and post-boss Passage; no old-gate opening. Verify visible RF-12 refusal and L3 off-screen departure without following. Play and read dialogue in context. Approve the five-level production milestone. |
| G4 full campaign | L6–L10 including non-service checkpoints, archive evidence and timestamp-clock test, machine proxy, final receipt and restart. Confirm there is a complete ending, not a content stub. |
| G5 release | Accepted art/audio/font, measured manifests, no old player-facing identifiers/content/saves, full offline game on Linux with Steam-targeted packaging, settings and recovery. No missing or proxy assets; independent playthrough and actual performance measurement. Compare gameplay feel, visual readability and observed performance against an identifiable actual Astra build under comparable conditions, recording build identity, hardware/software, display/input settings, scenario, method and observed results. If no actual build is available, mark the Astra comparison unverified; do not substitute a different reference or claim a pass. |

**Required regression scenarios:**

| Test | Observable result |
|---|---|
| Movement and body | Two/one/zero legs and arms match §2 capabilities. Interrupted holds cancel. Detach costs health; replace/regrow clear the right loose state when permitted; no immortal/heal side effect. Zero limbs cannot softlock a required route. |
| Proof and save | All four task families complete with the proper evidence; acceptance/reset/failure/certification commit only exact snapshots; crash/restart around pending and acknowledgment does not duplicate or invent receipts. |
| Regeneration evidence protection (RF-12) | At both channel start and completion, receiver and plate evidence held by an active attempt with unsaved proof produces a published reason code and visible reason, with no restoration, loose-limb loss, generation advance or evidence removal. Evidence-ready, pending and failed/mismatched saves are not durable proof; only exact acknowledgment releases protection. Include a case allowed at start but protected at completion; verify allowed regeneration after saved proof and when no active-attempt evidence is held. |
| Passage-only following | Content validation rejects following outside Passage. L3-S3 lets Ansel leave through the cellar off-screen while Sol holds the latch and meet at the safe pause without a following state. L4/L5 following binds only to the accepted Passage actor/gate and stops with its lifecycle; other appearances are authored positions/transitions. |
| Two encounters | Protection, exposure, relay and thresholds match actual source semantics; damage only during exposed recovery; second target is hardware, not Hale. Save before defeat; no third encounter; post-Rook Passage reachable. |
| Pier Nine | Log shows 02:13 and 02:24 emergency release; old gate remains shut; separate grille and latch support Ansel and one-leg route; regeneration cannot destroy evidence before save. |
| Script and clock evidence | L2 identifies hoist office, continuity-test purpose, graft-collar contact and fee on the receipt without a sale. L5 contains the Concern premium line; L9 explains procedural notification. L9 timer/strike success within authored tolerance certifies the reader's timestamp clock and supports the 02:13/02:24 interval, never clearance truth; failed/out-of-tolerance trials do not certify and remain retryable. Final game/PDD wording is consistent; no extra service mechanic. These narrative improvements are non-blocking, with any unfinished item recorded explicitly rather than silently omitted. |
| Evidence and ending | Required K1–K17 appear in order and can be reread or replayed safely; do not require sound. Original remains untouched; final receipt stays only the pending sale, refers licence review; no duplicate closing, no action after ending. |
| Accessibility and art | Mute, grey scale and smallest supported window: dialogue, sockets, telegraphs, active danger, immunity, refuge, refusal and clue timestamps remain legible. Test generated parts after pixel conversion and on real backgrounds. |
| Release | Clean start, full run, restart, completion, native shutdown and recovery; verify no old product strings, player-facing identifiers, assets or profile writes. No source guide violations introduced. Actual duration/frame time measured rather than claimed. |

**Evidence status and comparison protocol:** no game gate is marked passed by this document. The Astra comparison is **unverified**: no identifiable actual build or comparable benchmark material is supplied with this revision. Qualification must obtain and identify an actual Astra build before making that comparison; absence remains an explicit unverified item, not a claim of equivalent quality. Compare the same hardware/software environment, comparable input/display settings and representative gameplay conditions, documenting unavoidable differences. Record qualitative gameplay-feel/readability observations separately from measured performance and limitations. Software-rendering or display-free simulation timings are not reference-hardware results. The 45–75 minute human first-clear target remains **unmeasured**; a scripted route is only a scripted lower bound, not a human first clear. Record the checked build, player/test conditions, reading/retries and actual elapsed time when a human playthrough occurs. This document change neither executes that comparison nor measures that duration. The requested script clarifications and final traceability table are non-blocking; this does not waive RF-12, supported following or other core release criteria.

## 13. Decisions and production limits

- **Adoption and authority:** the owner delegated adoption of the PDD's proposed story and compact scope, subject to the requested corrections. This maintained revision records that adoption, not a new request for approval or a claim of production acceptance. The local emergency release at 02:24 (Sol chose to wait), single ending and seven ordinary services are fixed story/scope decisions. Ignition origin and the cause of Sol's regeneration remain deliberately unresolved; the signature, emergency delay, responsibility, physical routes and final consequence are fixed. No additional lore, cult, secret entity or franchise connection is required to finish the game.
- **Owner decision — Astra comparison in G5:** adopted under delegated authority. Compare gameplay feel, visual readability and observed performance with an identifiable actual Astra build under comparable conditions, following §12. No substitute reference and no inferred pass. With no such build available to this revision, the comparison is unverified; it is not performed by this document change.
- **Owner decision — mockup-to-assets workflow:** adopted under delegated authority. Use the mockup as a layout and colour proof, with separately produced runtime assets as specified in §§7, 9 and 10, never slices of the flattened scene. Approval of a concept does not imply acceptance of its dependent runtime files.
- **Owner decision — price and duration:** adopted under delegated authority. USD 4 is the target price; 45–75 minutes including reading and ordinary retries is the first-clear design target, not a measured result or promise. Reusable modular art, no VO and the compact cue list keep the minimum complete product within scope. Tune duration and difficulty by actual human play, not word count, a scripted route or an arbitrary benchmark. If a feature threatens shipping, cut decorative work before core movement, readable clues or a complete ending.
- **Language, platform and production:** English is the source and shipped player-facing language. Linux x86-64 and Steam are the only current targets; other platforms are deferred. Pixel dimensions/palette follow prototype measurement and owner-controlled conversion. Use the adopted OpenAI image/reference-editing workflow and original generated audio/licensed font approach in §10, verifying actual access rather than assuming it. Budget and detailed execution approvals do not authorize new accounts, payment arrangements, terms acceptance or Steam uploads. Confirm file transport and actual reference assets before jobs. Existing resources may replace a planned new file only after compatibility and licence checks.
- **Corrections and non-blocking improvements:** RF-12 is the required visible evidence-protection rule, not merely a G0 assumption. Ansel's L3 cellar exit is off-screen while Sol holds the latch, and following stays inside Passage. The L2 commissioner/contact/fee explanation, Rook's L5 premium, the archive's procedural notice, the L9 timestamp-clock clarification and English-language clarification are incorporated non-blocking improvements without a new service mechanic. Exact shared L2 work-order wording remains open with `plan-engine`; its facts are settled. The requested ten-row traceability table below is non-blocking and complete as documentation. Playable scenes belong to `plan-engine`, tester documentation to `release-packaging`, and game/PDD consistency and actual test evidence to `qualification`; none is asserted complete here.

### Requirements-to-sections traceability

| Requirement | Maintained sections and acceptance reference |
|---|---|
| Preserve the complete compact design, screenplay, asset schedule and acceptance criteria | §§1–13; all ten levels, seven tickets, two encounters, one ending and 59 image jobs retained. |
| RF-12 protects unsaved evidence at regeneration start and completion with a published code and visible reason | §§2.2, 2.5–2.7, 2.10, 4, 8, 11 RF-12; §12 regeneration regression. |
| Ansel exits the L3 cellar off-screen while Sol holds the latch; following stays inside Passage | §§2.7, 4, 5 L3-S3/L4/L5, 7, 9.3/9.5, 11; §12 following regression. |
| L2 hoist office commissions and pays for the continuity test; graft-collar contact, temporary equipment and receipt fee explained | §5 L2-S2/L2-S3, §§3, 4, 7–9, 11; §12 script regression; exact shared wording open, non-blocking. |
| Rook says the Concern pays more for Sol than an ordinary debtor | §5 L5-S2, §3 chronology/cast/K9, §7; §12 script regression; non-blocking improvement. |
| Archive clerk procedurally notifies the Concern of a programme-folio request | §5 L9-S1/L9-S2, §3 chronology/cast, §7; §12 script regression; non-blocking improvement. |
| L9 reuses timed record-and-strike with authored tolerance to certify the timestamp clock, not clearance truth | §5 L3-S1/L9-S1–S3, §3 K15–K17, §§4, 7–9, 11; §12 clock regression; non-blocking improvement. |
| English source and shipped language; Linux/Steam-only minimum scope and downstream documentation ownership | §§1, 5, 8–11 RF-04, 13; §12 consistency/release checks. |
| Record adopted owner decisions: G5 Astra comparison, mockup as layout/colour proof with separate assets, USD 4 and 45–75 minute targets | §§1, 7, 10, 12 G5, 13 owner-decision entries; adoption under delegated authority, not measured acceptance. |
| Compare actual identifiable Astra builds under comparable conditions or mark unverified; do not claim human duration measured; end with ten-row traceability | §§12–13; Astra unverified and human first-clear unmeasured; this final table has ten requirement rows and is non-blocking. |
