// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"fmt"
	"strings"
)

// englishRequiredKeys is the surviving shared interface contract. Authored level
// text is validated through the fields that consume it, not this inventory.
const englishRequiredKeys = `
TXT-TITLE-SUBTITLE TXT-NOTICE-ADULT
TXT-MENU-CONTINUE TXT-MENU-NEW TXT-MENU-SETTINGS TXT-MENU-EXIT TXT-MENU-RESUME TXT-MENU-LEDGER TXT-MENU-CONTROLS TXT-MENU-RETURN TXT-MENU-TITLE TXT-MENU-CONFIRM TXT-MENU-CANCEL TXT-MENU-RETRY TXT-MENU-REPLAY TXT-MENU-END TXT-MENU-NEW-WARN TXT-MENU-QUIT-WARN TXT-MENU-SWITCH-WARN TXT-MENU-SKIP TXT-MENU-FOCUS TXT-MENU-CONTROLLER TXT-MENU-LOAD
TXT-SET-DISPLAY TXT-SET-AUDIO TXT-SET-INTERFACE TXT-SET-ACCESS TXT-SET-CONTROLS TXT-SET-WINDOWED TXT-SET-BORDERLESS TXT-SET-FULLSCREEN TXT-SET-RESOLUTION TXT-SET-VSYNC TXT-SET-APPLY TXT-SET-DISPLAY-CONFIRM TXT-SET-DISPLAY-FAIL TXT-SET-MASTER TXT-SET-MUSIC TXT-SET-EFFECTS TXT-SET-AMBIENCE TXT-SET-TEXT-SIZE TXT-SET-DIALOGUE-CAPTIONS TXT-SET-SOUND-CAPTIONS TXT-SET-CAPTION-BACK TXT-SET-SHAKE TXT-SET-MOTION TXT-SET-CONTRAST TXT-SET-BLOOD TXT-SET-HOLD TXT-SET-HOLD-DESC TXT-SET-RANGE TXT-SET-MONO TXT-SET-OFF TXT-SET-ON TXT-SET-LOW TXT-SET-FULL TXT-SET-REDUCED TXT-SET-DEFAULTS TXT-SET-DUPLICATE TXT-SET-CONTENT TXT-SET-SAVE-FAIL
TXT-CTRL-LEFT TXT-CTRL-RIGHT TXT-CTRL-DOWN TXT-CTRL-JUMP TXT-CTRL-AIM TXT-CTRL-MELEE TXT-CTRL-THROW TXT-CTRL-EVADE TXT-CTRL-INTERACT TXT-CTRL-PAYLOAD TXT-CTRL-LARM TXT-CTRL-RARM TXT-CTRL-LLEG TXT-CTRL-RLEG TXT-CTRL-REMOVE TXT-CTRL-REGEN TXT-CTRL-LEDGER TXT-CTRL-PAUSE TXT-CTRL-MENU TXT-CTRL-RECOVERY
TXT-HUD-HEALTH TXT-HUD-FECES TXT-HUD-CREDIT TXT-HUD-NO-LEGS TXT-HUD-NO-ARMS TXT-HUD-LOW TXT-HUD-PROTECTED TXT-HUD-EXPOSED TXT-HUD-PHASE TXT-HUD-CHANNEL-COST TXT-HUD-INTERRUPTED TXT-HUD-EMPTY TXT-HUD-BLOCKED TXT-HUD-OBJECTIVE
TXT-LED-SERVICES TXT-LED-CONSEQUENCES TXT-LED-TUTORIALS TXT-LED-AVAILABLE TXT-LED-ACTIVE TXT-LED-READY TXT-LED-CERTIFIED TXT-LED-FAILED TXT-LED-WARNING TXT-LED-TRACK TXT-LED-RESET TXT-LED-RECOVERY TXT-LED-RECEIPT
TXT-EVD-SUP TXT-EVD-RES TXT-EVD-UTL TXT-EVD-PRV TXT-EVD-READY TXT-EVD-FAILED TXT-EVD-EXISTING TXT-FAIL-SEAL TXT-FAIL-ADULT TXT-FAIL-FUSE TXT-FAIL-RECORD TXT-FAIL-TARGET TXT-RECEIPT-HEADING TXT-RECEIPT-DETAIL TXT-CONSEQUENCE-HEADING TXT-CONSEQUENCE-DETAIL TXT-ATTEMPT-HEADING TXT-GATE-MISSING
TXT-SAVE-PENDING TXT-SAVE-OK TXT-SAVE-ERROR TXT-SAVE-DETAIL TXT-SAVE-RETRY TXT-SAVE-RELOAD TXT-SAVE-EXIT TXT-SAVE-DISCARD TXT-DEATH-HEADING TXT-DEATH-PRESERVED TXT-DEATH-DESTINATION TXT-RETURN-WARN TXT-RETURN-NOFEE TXT-REC-LOAD TXT-REC-RESET TXT-REC-READY TXT-REC-OLDER TXT-REC-UNKNOWN TXT-REC-BROKEN TXT-REC-SELECTOR TXT-REC-SELECT TXT-REC-NEW-CONFIRM TXT-REC-SETTINGS TXT-CHECKPOINT TXT-REPLAY-INFO TXT-REC-UNCLEAN TXT-REC-OLDER-LOSS
TXT-RES-FOLLOW TXT-ACT-SUP-PAD TXT-ACT-SUP-CERTIFY TXT-ACT-RES-GATE TXT-ACT-RES-WAIT TXT-ACT-RES-REFUGE TXT-ACT-UTL-PADDLE TXT-ACT-UTL-BYPASS TXT-ACT-UTL-METER TXT-ACT-PRV-RECORDER TXT-ACT-PRV-CAMERA TXT-ACT-PRV-TERMINAL
TXT-EVIDENCE-SUP TXT-EVIDENCE-RES TXT-EVIDENCE-UTL TXT-EVIDENCE-PRV TXT-REASON-GROUNDED TXT-REASON-PLATE TXT-REASON-THREAT TXT-REASON-BUSY TXT-REASON-PUSH TXT-REASON-REFILL TXT-REASON-ARM TXT-REASON-THROW-LIMB TXT-REASON-REMOVE TXT-REASON-REPLACE TXT-REASON-REGEN TXT-REASON-RES-LATCH TXT-REASON-RES-WAIT TXT-REASON-RESET TXT-REASON-EVIDENCE
TXT-BOSS-PROTECTION TXT-BOSS-EXPOSED TXT-BOSS-RELAY-A TXT-BOSS-RELAY-B
TUT-MOV TUT-INT TUT-LED TUT-CBT TUT-CRD TUT-LIM TUT-LIM-PLATE TUT-UTL TUT-FEC TUT-FEC-PRACTICE TUT-REC TUT-REC-DEATH TUT-BOSS
CAP-DIRECTION CAP-LEFT CAP-RIGHT CAP-ABOVE CAP-NEAR CAP-MOVE CAP-JUMP CAP-LAND CAP-SWING CAP-HIT CAP-HURT CAP-TEAR CAP-REPLACE CAP-REGEN CAP-HEADBUTT CAP-COLLAPSE CAP-LIMB-FLIGHT CAP-LIMB-IMPACT CAP-LIMB-BOUNCE CAP-LIMB-RETRIEVE CAP-PLATE CAP-FEC-RELEASE CAP-FEC-HIT CAP-FEC-CAMERA CAP-FEC-SMEAR CAP-FEC-SLIP CAP-FEC-EMPTY CAP-FEC-REFILL CAP-SERVICE-SEAL CAP-SERVICE-TROLLEY CAP-SERVICE-LATCH CAP-SERVICE-PADDLE CAP-SERVICE-BYPASS CAP-SERVICE-METER CAP-SERVICE-RECORDER CAP-SERVICE-CAMERA CAP-WARN-ENEMY CAP-WARN-RANGED CAP-WARN-HAZARD CAP-WARN-CRUSHER CAP-RELAY-PROTECT CAP-RELAY-BREAK CAP-UI-FOCUS CAP-UI-CONFIRM CAP-UI-CANCEL CAP-UI-INVALID CAP-UI-LEDGER CAP-UI-PENDING CAP-UI-SAVED CAP-UI-ERROR
`

// ValidateSharedKeys checks the shipped interface and built-in semantic vocabulary.
// Small fixture catalogues need only validate the keys their consumer supplies.
func (catalogue *Text) ValidateSharedKeys(ctx context.Context) (err error) {
	defer mon.Task()(&ctx)(&err)

	if catalogue == nil {
		return ErrInvalid.New("missing English catalogue")
	}
	for _, id := range strings.Fields(englishRequiredKeys) {
		if err = catalogue.requireLocaleKey(ctx, "shared interface", id, "", ""); err != nil {
			return err
		}
	}

	return catalogue.ValidateKeys(ctx,
		[]ObjectiveKey{ObjectiveDeliverFreight, ObjectiveDepositGraft, ObjectiveGuidePassage, ObjectiveWitnessAct, ObjectiveInspect, ObjectiveExit, ObjectiveClosing},
		[]RejectionKey{RejectionRegenEvidence, RejectionPrerequisite, RejectionActiveTicket, RejectionSealed},
		[]StateKey{StatePending, StateFailed, StateSaved, StateProtected, StateExposed, StateRefuge, StateEvidenceReady, StateWaiting, StateFollowing, StateDeparting, StateTelegraph, StateActive, StateRecovery, StateDefeated, StateSealed},
	)
}

// ValidateKeys requires every supplied objective, rejection and state key to
// resolve. Empty keys are errors; callers omit optional unpublished keys.
func (catalogue *Text) ValidateKeys(ctx context.Context, objectives []ObjectiveKey, rejections []RejectionKey, states []StateKey) (err error) {
	defer mon.Task()(&ctx)(&err)

	if catalogue == nil {
		return ErrInvalid.New("missing English catalogue")
	}
	for _, key := range objectives {
		if err = catalogue.requireLocaleKey(ctx, "objective", string(key), "", ""); err != nil {
			return err
		}
	}
	for _, key := range rejections {
		if err = catalogue.requireLocaleKey(ctx, "rejection", string(key), "", ""); err != nil {
			return err
		}
	}
	for _, key := range states {
		if err = catalogue.requireLocaleKey(ctx, "state", string(key), "", ""); err != nil {
			return err
		}
	}

	return nil
}

// ValidateLevelKeys checks every text-bearing level and boss field, including
// optional object states when present. It does not require absent later levels
// or validate geometry, prerequisites or campaign completeness. Scene bindings
// cannot silently borrow another level's text or change an authored speaker.
func (catalogue *Text) ValidateLevelKeys(ctx context.Context, levels *LevelSet) (err error) {
	defer mon.Task()(&ctx)(&err)

	if catalogue == nil {
		return ErrInvalid.New("missing English catalogue")
	}
	if levels == nil {
		return ErrInvalid.New("missing levels for locale validation")
	}
	for _, document := range levels.Levels {
		if err = catalogue.validateDocumentKeys(ctx, document); err != nil {
			return err
		}
	}
	for _, boss := range levels.Bosses {
		owner, reference := string(boss.ID), string(boss.Level)
		if err = catalogue.requireLocaleKey(ctx, owner, string(boss.Name), reference, ""); err != nil {
			return err
		}
		for _, attack := range boss.Attacks {
			if err = catalogue.requireLocaleKey(ctx, owner, string(attack.Marker), reference, ""); err != nil {
				return err
			}
		}
		for _, relay := range boss.Relays {
			if err = catalogue.requireLocaleKey(ctx, owner, string(relay.Marker), reference, ""); err != nil {
				return err
			}
		}
	}

	return nil
}

func (catalogue *Text) validateDocumentKeys(ctx context.Context, document LevelDocument) (err error) {
	defer mon.Task()(&ctx)(&err)

	level := document.Level
	owner := string(level.ID)
	keys := []PresentationID{level.Name, PresentationID(level.Goal)}
	for _, section := range level.Sections {
		keys = append(keys, section.Name, section.Risk)
	}
	for _, object := range level.Objects {
		keys = append(keys, object.Presentation)
		if object.State != "" {
			keys = append(keys, PresentationID(object.State))
		}
	}
	for _, task := range document.Tasks {
		keys = append(keys, task.Title, PresentationID(task.Objective), task.ReceiptText)
	}
	for _, observation := range document.Observations {
		keys = append(keys, observation.Title)
	}
	if level.Ending != nil {
		keys = append(keys, level.Ending.Text)
	}
	for _, key := range keys {
		if err = catalogue.requireLocaleKey(ctx, owner, string(key), owner, ""); err != nil {
			return err
		}
	}
	for _, scene := range document.Scenes {
		for _, unit := range scene.Units {
			speaker := unit.Speaker
			if unit.Kind == UnitCaption {
				speaker = unit.Perceiver
			}
			if err = catalogue.requireLocaleKey(ctx, scene.ID, string(unit.Text), owner, speaker); err != nil {
				return err
			}
		}
	}

	return nil
}

func (catalogue *Text) requireLocaleKey(ctx context.Context, owner, id, reference, speaker string) (err error) {
	defer mon.Task()(&ctx)(&err)

	if err = ctx.Err(); err != nil {
		return err
	}
	if catalogue == nil {
		return ErrInvalid.New("missing English catalogue")
	}
	entry, exists := catalogue.Entry(id)
	if !exists {
		return ErrInvalid.Wrap(fmt.Errorf("%s: text %q: %w", owner, id, ErrMissingReference))
	}
	if !validPresentationID(id) {
		return ErrInvalid.New("%s: invalid presentation key %q", owner, id)
	}
	if reference != "" && entry.Reference != "" && entry.Reference != reference {
		ownedTask := false
		for _, task := range CanonicalRegistry(ctx).Tasks {
			if string(task.ID) == entry.Reference && string(task.Level) == reference {
				ownedTask = true
				break
			}
		}
		if !ownedTask {
			return ErrInvalid.Wrap(fmt.Errorf("%s: text %s belongs to %s: %w", owner, id, entry.Reference, ErrMissingReference))
		}
	}
	if entry.Speaker != "" && entry.Speaker != speaker {
		return ErrInvalid.New("%s: text %s has mismatched speaker", owner, id)
	}

	return nil
}
