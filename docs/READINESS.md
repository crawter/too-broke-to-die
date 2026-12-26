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

**Open · Blocks first play for the reporting player · Specification only**

The player could not identify how to start a new campaign and reported an unreadable, cluttered menu. The report establishes a usability failure. A malfunction of the New Game command remains unconfirmed.

| Class | Evidence |
| --- | --- |
| Product, Design | A fresh profile shows an unavailable Continue before New Game. New Game receives focus, but the first row advertises an impossible action. |
| Direction, Interaction | The [menu brief](the-last-receipt/direction.md#menus-and-interface) puts variable ticket actions before Resume. The first choice changes with the level. |
| Writing, Interaction | Continue dismisses the notice and also loads a campaign. Previous and Next move focus by one item. Cancel also labels ordinary back navigation. |
| Engineering | [Menu handling](../internal/tbtd/desktop/render/menus.go) resets focus on screen changes. Back on the pause root emits no resume selection. [Frame handling](../internal/tbtd/session/frame.go) requires one. |
| Validation | [Qualification](qualification.md) distinguishes layout and native probes from review of composed screens. No successful unaided first launch was supplied for this report. |

**Ownership gap.** The available evidence does not establish who approved the player journey. Product owns the action hierarchy, design and direction own screen composition, and writing owns labels after the actions are defined. These are proposed responsibilities. The implementation history does not establish that a writer made the design decisions.

### Proposed screens

| Screen | Initial focus | Other actions in order |
| --- | --- | --- |
| Content notice | Acknowledge | Audio, Accessibility, Quit |
| No campaign | New Game | Settings, Quit |
| Saved campaign | Continue | New Game, Settings, Quit |
| Unreadable save | Recover Save | Settings, Quit |
| Pause | Resume | Journal, Settings, Restart Checkpoint, Main Menu |

Keep the existing warning. Acknowledge opens the title. While checking the profile, show Checking save… with Settings and Quit available. Never carry a press across a screen change or move focus away from a choice the player has made. Show the level and checkpoint only for a verified save. New Game starts immediately on a clean profile. Replacing progress requires explicit confirmation.

**Title.** Frame Sol, the crate and the terminal on the right of Lantern Quay. Reserve the dark left side for the title and three or four actions. Set cream Noto Sans over ink teal. Use an ochre field and pointer for focus. Keep secondary actions quiet and separate Quit by spacing. No page controls on the title or pause root.

**Pause.** Freeze the underlying scene. Keep Sol visible beside the panel. Show the level name above the actions. Separate checkpoint restart and return to title from routine actions. State the actual loss before discarding work. Focus Cancel and name the destructive action on the other button.

**Journal.** Keep Tab as a shortcut to the existing ledger. Group tickets, saved receipts and recorded evidence here. Expose available job actions beside the relevant ticket with the current objective. Before removing any pause action, verify an equivalent route under the same level, location and save conditions. Preserve all seven tickets and the separate closing certification.

**Settings.** Keep Display, Audio, Interface, Accessibility and Controls. Separate category navigation from values. Show Apply only for pending edits. Preserve immediate display and binding changes. Capture a requested input directly, explain conflicts and allow cancellation. Keep essential accessibility options visible. Add no Advanced category without a specific group of secondary options.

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

### Acceptance

- Observe a first-time player starting unaided from a clean profile, then returning through Continue. Record hesitation, wrong selections and the first playable frame.
- Inspect actual title and pause captures at 1280 × 720 with 100%, 125% and 150% text. All root actions fit without scrolling. Captions, save notices and focus marks remain legible together.
- Exercise keyboard, mouse and controller paths, including backtracking, cancelled replacement, interrupted input, failed saves and recovery. Verify unchanged progress after cancellation.
- Complete the campaign through the revised routes. Check each relocated action, evidence rereading and the final certification. Update affected startup and replay checks and reconcile the menu brief with the accepted design.

**Fix Forward** — Pending process review.  
**Verification** — Pending implementation and player review.
