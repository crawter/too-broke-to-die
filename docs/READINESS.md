# READINESS

The Last Receipt entered post-development review on 26 December 2026. Each PR title starts with `[READINESS-NNN]`. Use the next unused number and link the corresponding story here. Keep the report, proposed change and verification result distinct. A merged specification alone does not close a story.

| Class | Review question |
| --- | --- |
| Product | Can the player complete the intended task without instruction? |
| Design | Can the player identify the primary action and read the choices? |
| Direction | Do composition, staging and tone belong to this game? |
| Interaction | What happens on selection, cancellation and return? |
| Writing | Does each label predict its effect? |
| Engineering | Does the implementation preserve the agreed behavior and player data? |
| Validation | Which failure could the acceptance checks miss? |
| Ownership | Who decides and who accepts the result? |

## READINESS-001 — Starting and resuming play

**Implemented in [PR #136](https://github.com/crawter/too-broke-to-die/pull/136) · Awaiting player review**

The player could not identify how to start a new campaign and reported an unreadable, cluttered menu. The report establishes a usability failure. A malfunction of the New Game command remains unconfirmed.

| Class | Evidence before the change |
| --- | --- |
| Product, Design | A fresh profile shows an unavailable Continue before New Game. New Game receives focus, but the first row advertises an impossible action. |
| Direction, Interaction | The [menu brief](https://github.com/crawter/too-broke-to-die/blob/8f9c456023d2901dea1e9279b3f08d60fb744f69/docs/the-last-receipt/direction.md#menus-and-interface) puts variable ticket actions before Resume. The first choice changes with the level. |
| Writing, Interaction | Continue dismisses the notice and also loads a campaign. Previous and Next move focus by one item. Cancel also labels ordinary back navigation. |
| Engineering | [Menu handling](https://github.com/crawter/too-broke-to-die/blob/8f9c456023d2901dea1e9279b3f08d60fb744f69/internal/tbtd/desktop/render/menus.go) resets focus on screen changes. Back on the pause root emits no resume selection. [Frame handling](https://github.com/crawter/too-broke-to-die/blob/8f9c456023d2901dea1e9279b3f08d60fb744f69/internal/tbtd/session/frame.go) requires one. |
| Validation | [Qualification](qualification.md) distinguishes layout and native probes from review of composed screens. No successful unaided first launch was supplied for this report. |

**Ownership gap.** Visual direction covered menus. No assignment in the supplied R1 material required a reviewer to challenge the action order from a first-time player’s perspective.

### Menu design

| Screen | Initial focus | Other actions in order |
| --- | --- | --- |
| Content notice | Acknowledge | Audio, Accessibility, Quit |
| No campaign | New Game | Settings, Quit |
| Saved campaign | Continue | New Game, Settings, Quit |
| Unreadable save | Recover Save | Settings, Quit |
| Pause | Resume | Journal, Settings, Restart Checkpoint, Main Menu |

Keep the existing warning. Acknowledge opens the title. While checking the profile, show Checking save… with Settings and Quit available. Never carry a press across a screen change or move focus away from a choice the player has made. Show the level and checkpoint only for a verified save. New Game starts immediately on a clean profile. Replacing progress requires explicit confirmation.

**Title.** A suspended iron prosthetic hand dwarfs Sol on the quay. A paper receipt trails into the water. Use this image only on the title screen as an allegory of debt. It establishes no event or supernatural cause in the story. Keep the left third dark. Set the two-line title in an ivory serif treatment and the live controls in Noto Sans. Render the choices separately from the artwork. Use a brass diamond, underline and brighter text for focus. No page controls on the title or pause root.

**Pause.** Freeze the underlying scene. Use a charcoal side panel with the title screen’s focus treatment. Keep the active level behind it. Keep Sol visible beside the panel. Show the level name above the actions. Separate checkpoint restart and return to title from routine actions. State the actual loss before discarding work. Focus Cancel and name the destructive action on the other button.

**Journal.** Keep Tab as a shortcut to the existing ledger. Group tickets, saved receipts and recorded evidence here. Expose available job actions beside the relevant ticket with the current objective. Before removing any pause action, verify an equivalent route under the same level, location and save conditions. Preserve all seven tickets and the separate closing certification.

**Settings.** Keep Display, Audio, Interface, Accessibility and Controls. Separate category navigation from values. Show Apply only for pending edits. Preserve immediate display and binding changes. Capture a requested input directly, explain conflicts and allow cancellation. Keep essential accessibility options visible. The [product readiness instruction](#product-readiness-for-game-menus) requires an Advanced entry. The current category list does not yet meet that requirement.

### Escape and controller Back

| Context | Result |
| --- | --- |
| Live play or scene | Pause without skipping dialogue or advancing time. The controller Menu button opens pause. |
| Pause root | Resume the suspended state once focus and input-release checks pass. |
| Nested screen or document opened from Journal | Return one level with focus and scroll restored. A direct Tab entry returns to play unless focus loss requires pause. |
| Pending settings edits | Offer Apply, Discard or Stay. Escape on this prompt means Stay. |
| Binding capture or confirmation | Cancel only the current operation. |
| Notice or title | Stay on screen. Quit remains explicit. |
| Saving, recovery, death or ending | Never bypass a required decision, acknowledge a save, restart or skip the ending. Preserve the existing explicit actions. |

One press causes at most one transition. Focus loss and controller disconnect never resume play automatically.

### Interaction review

These routes describe the current desktop implementation before the proposed Advanced revision. The earlier browser prototype had only an in-memory save.

| Route | Expected result |
| --- | --- |
| Notice → Acknowledge → New Game | One deliberate activation per screen. No save warning. |
| Play → Escape → Escape | Resume at the same moment without a gameplay input. |
| Pause → Settings → Display → Back → Back | Focus returns to Display, then Settings. The game stays paused. |
| Play → Tab → Back | Return to play. Opening Journal from pause returns to pause instead. |
| Pause → Main Menu → New Game → Cancel | Preserve the campaign and return focus to New Game. Continue remains available. |

### Acceptance

- From a clean profile, exercise the notice, New Game, first playable frame, restart and Continue. Independently inspect the initial choices before reading the intended route. Record what the reviewer selected and why. Report human usability only if observed.
- Inspect actual title and pause captures at 1280 × 720 with 100%, 125% and 150% text. All root actions fit without scrolling. Captions, save notices and focus marks remain legible together.
- Exercise keyboard, mouse and controller paths, including backtracking, cancelled replacement, interrupted input, failed saves and recovery. Verify unchanged progress after cancellation.
- Complete the campaign through the revised routes. Check each relocated action, evidence rereading and the final certification. Update affected startup and replay checks and reconcile the menu brief with the accepted design.

### Implementation and evidence

The desktop title now draws live actions over an embedded illustration. The clean profile has three choices. Pause has five stable choices. Journal builds its job list from the session’s available actions. Settings opens a category list and checks for pending changes on the way back.

The previous navigation test moved the pointer while sending keyboard and controller input. With hover enabled, that moved focus twice. Each test now drives one device at a time. The pointer test also releases outside a row to check that it does not activate.

### Reopened after the first player run

The first review missed the transition from New Game through the worker’s first line to Escape and back. I accepted six isolated menu examples while the player still saw competing interface layers on the quay. The reported frames establish the following failures.

| Class | What the player saw | Check for the repair |
| --- | --- | --- |
| Product and interaction | A routine reset message interrupted a conversation and appeared again on pause. | Queue routine notices for play. Keep save failures, confirmations and hazard warnings available when needed. |
| Direction and design | Aim guides surrounded the actors. A nearly empty dialogue box covered the action. Pause could cover Sol. | Inspect the first exchange with the mouse over the scene. The collar and crate should be visible. Place pause controls on the opposite side from Sol. |
| Writing | “Sol perceives” introduced a sentence that already named Sol. | Preserve the authored sentence once. Identify the listener for an unattributed sound. |
| Engineering | Scene text remained above the pause panel. A ticket could inherit another ticket’s objective. | Pause and return on the same caption. Change ticket focus without tracking it. Only the matching receipt and objective belong beside the selection. |
| Validation and ownership | The first review checked navigation and a small set of separate screens. | Review the rendered sequence and the actions together. Record who played it before closing this story. |

The dialogue panel fits the current page. Continue and Skip scene share the focus treatment used in pause, settings and confirmations. The ledger keeps Back available and shows the selected ticket beside its details. An empty evidence index explains why only Back is available.

[Linux menu verification](https://github.com/crawter/too-broke-to-die/actions/runs/51952766505/job/160628142072) passed on `b32da05`. It covered repository lint, desktop, input, rendering, committed layouts, direction documentation and native drawing under Xvfb. The menu test draws 41 constructed states at 100%, 125% and 150% at 1280 × 720. The quay test and the pause transition test exercise separate paths. The previews use game assets and fixture data. They do not establish that a player completed the sequence.

### Fix Forward

Use [Product readiness for game menus](#product-readiness-for-game-menus) when briefing, planning and reviewing the next game or platform.

**R1 evidence.** The direction assignment already listed Continue first, ticket actions before Resume and a reused quay background. The menu task checked reachability, the clean-profile task checked save handling, and the interface task checked drawing with synthetic assets. All three could pass with an unclear first choice.

Brief item 17 requested model review at display size. Its criteria covered visual consistency, legibility and geometry. Plan review flagged the missing capture path. The plan retained that limitation because no listed workflow could show the running game to a model. Even a successful image review under those criteria would leave action priority untested.

**Proposed instruction changes for player-facing work**

| Owner | Instruction |
| --- | --- |
| Brief writer and sufficiency checker | Name the player’s goal, entry state and visible outcome. Separate required actions from inherited layout. Reject an acceptance scenario that gives away the choice it intends to test. |
| Planner and plan reviewer | Assign the interaction decisions before splitting behavior and art. Name the task that verifies their combined result after real assets are bound. Check that the reviewer can receive the evidence. |
| Visual direction writer and reviewer | For each root state and overlay, specify the first visible action, focus, secondary actions and return path. Challenge any inherited order or composition that obscures the goal. Preserve required operations. |
| Prompt writer and code reviewer | Carry that state table into implementation and tests. Vary profile and job state. Check the visible label, selected action and resulting state together, including one Back press. |
| Integrated review | Give a fresh reviewer an actual frame and a goal such as “start your first shift”. Record the predicted choice before revealing the expected path. Compare it with the input trace. Review visual tone separately against the art direction. |

If frame inspection is unavailable, run the interaction tests and report visual review as unverified. Do not infer human approval from plan acceptance. Keep merge repair limited to integration failures.

**Open checks** — Unaided first play, physical controller use, a complete visual review of all size and state combinations and a full campaign run remain unverified. Adoption of the proposed instructions belongs to the separate Fix Forward review.

## Product readiness for game menus

**Instruction for the planner.** Treat the player interface as a required part of every game. Before assigning individual screens, name the product owner, the reusable implementation and the person who will review the running game. Plan the complete route from first launch to play, pause, recovery and exit. Give each screen one clear primary action. Default to the safe choice before irreversible changes. Include screens reached from gameplay as well as the title.

### What to reuse

| Owner | Responsibility |
| --- | --- |
| Shared library or modules | Navigation stack, focus and Back, input routing, settings definitions and persistence, prompts, confirmations and recovery. Each setting declares its default, supported devices, valid values, when it takes effect and how to undo it. |
| Platform integration | Report available features and inputs. Handle system permissions, safe areas, interruption and return. Omit unsupported controls. Explain a temporarily unavailable choice when the player can restore it. |
| Game team | Supply actions, save consequences, required notices, wording, layout, art, typography and sound. Keep the same interaction rules across title, pause and overlays. |

Check existing libraries in the target language and engine first. Record which parts can be reused and what is missing. For Go, keep game-specific campaign types and rendering outside reusable navigation and settings logic. A second game should be able to supply different actions and artwork without copying that logic. Prefer an existing package or a small internal module over building a new engine for one screen.

### Settings and first launch

- Show the smallest useful set on the first Settings screen. Keep essential accessibility controls easy to reach before play. Always provide a visible **Advanced** button there. Give it meaningful supported options and a direct way back. An empty page or a disabled placeholder fails review.
- On desktop, keep common audio, text and display choices close. Put less frequent options such as VSync and individual audio channels in Advanced. On mobile, start with sound, readability and touch controls. Offer device-specific adjustments such as haptic strength only where supported.
- Distinguish a content warning, an agreement and an operating-system permission. Acknowledging a warning only dismisses it. For each required agreement, specify the decision, what is recorded and what declining does. Request optional permissions when the related feature is used. On refusal, keep unrelated play available. Omit prompts the game does not need.

### Evidence required for acceptance

For each shipped platform, record the entry state, intended player goal, first focused action, Back destination and effect on saved data. Give a reviewer the goal without the button sequence. Capture the actual choices and rendered result with each supported input family, the smallest supported view and the largest text setting.

Check first launch, return with a save, pause during dialogue, Advanced and Back, apply and relaunch, discard, failed save and recovery. Where applicable, decline a request and interrupt the game while a prompt is open. Fail review if a single press crosses two screens, focus is lost, text hides the action, or a setting silently resets. Record untested routes as open.

**The Last Receipt · open work.** The current Go desktop build shares settings between the title and pause. Its first screen lists categories. Verify a shorter path by exposing master volume, text size, window mode and direct access to Accessibility and Controls. Move VSync and channel mixing under Advanced. Check that Back restores focus to Advanced and that existing settings survive the change. Cross-game reuse and this settings revision have not been demonstrated.

**Practice behind the instruction.** [Epic Common UI](https://dev.epicgames.com/documentation/en-us/unreal-engine/common-ui-plugin-for-advanced-user-interfaces-in-unreal-engine) covers shared input and focus. [Lyra settings](https://dev.epicgames.com/documentation/unreal-engine/lyra-sample-game-settings-in-unreal-engine?lang=en-US) demonstrates platform filtering. [Xbox XAG 112](https://learn.microsoft.com/en-us/xbox/accessibility/xbox-accessibility-guidelines/112) covers predictable navigation. [Android permission guidance](https://developer.android.com/training/permissions/usage-notes) covers contextual requests. [Progressive disclosure](https://www.nngroup.com/articles/progressive-disclosure/) supports keeping secondary choices out of the first view. Requiring a button named Advanced is a project decision.
