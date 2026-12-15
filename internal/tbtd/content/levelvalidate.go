// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"fmt"
	"reflect"
	"slices"
)

const (
	minimumLevelSections = 2
	maximumLevelSections = 3
)

// TextResolver is the catalogue boundary used by authored content validation.
// Wording belongs to the catalogue; validation requires only an existing key.
type TextResolver interface {
	Entry(id string) (TextEntry, bool)
}

type levelValidator struct {
	mode     Mode
	text     TextResolver
	registry Registry
	levels   map[LocationID]LevelDocument
	owners   map[Prerequisite]LocationID
	present  map[Prerequisite]bool
	ids      map[string]bool
	err      error
}

// Validate checks supplied records without mutating their slices. Incremental
// permits canonical references into absent levels, never missing local records.
// Complete requires the entire registered campaign and all references resolved.
func (set *LevelSet) Validate(mode Mode, resolver TextResolver) (err error) {
	ctx := context.Background()
	defer mon.Task()(&ctx)(&err)

	if set == nil || nilTextResolver(resolver) || (mode != Incremental && mode != Complete) {
		return ErrInvalid.New("invalid level set, resolver or validation mode")
	}
	return validateLevelSet(ctx, set, mode, resolver)
}

// validateLevelSet permits a nil resolver only for constructor-side structural
// revalidation. The public Validate boundary always requires locale resolution.
func validateLevelSet(ctx context.Context, set *LevelSet, mode Mode, resolver TextResolver) (err error) {
	defer mon.Task()(&ctx)(&err)

	validator := &levelValidator{
		mode: mode, text: resolver, registry: CanonicalRegistry(ctx),
		levels: make(map[LocationID]LevelDocument), owners: make(map[Prerequisite]LocationID),
		present: make(map[Prerequisite]bool), ids: make(map[string]bool),
	}
	validator.check(set.ContentVersion == ProductContentVersion, "invalid campaign content version")
	validator.inventory(set)
	for _, document := range set.Levels {
		validator.level(document)
	}
	for _, boss := range set.Bosses {
		validator.boss(boss)
	}
	if validator.err != nil {
		return ErrInvalid.Wrap(validator.err)
	}
	return nil
}

func nilTextResolver(resolver TextResolver) bool {
	if resolver == nil {
		return true
	}
	value := reflect.ValueOf(resolver)
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Func, reflect.Interface, reflect.Slice, reflect.Chan:
		return value.IsNil()
	default:
		return false
	}
}

func (validator *levelValidator) check(valid bool, message string, args ...any) {
	if !valid && validator.err == nil {
		validator.err = fmt.Errorf(message, args...)
	}
}

func (validator *levelValidator) missing(valid bool, owner, reference string) {
	if !valid && validator.err == nil {
		validator.err = fmt.Errorf("%s: unresolved %q: %w", owner, reference, ErrMissingReference)
	}
}

func (validator *levelValidator) unique(namespace, id string) {
	key := namespace + ":" + id
	validator.check(ValidCampaignID(id) && !validator.ids[key], "invalid or duplicate %s identity %q", namespace, id)
	validator.ids[key] = true
}

func (validator *levelValidator) texts(keys ...PresentationID) {
	for _, key := range keys {
		validator.check(validPresentationID(string(key)), "invalid text key %q", key)
		if validator.text == nil {
			continue
		}
		_, ok := validator.text.Entry(string(key))
		validator.missing(ok, "text", string(key))
	}
}

func (validator *levelValidator) inventory(set *LevelSet) {
	for _, task := range validator.registry.Tasks {
		validator.owners[Prerequisite{Kind: PrerequisiteReceipt, ID: PrerequisiteID(task.ID)}] = task.Level
	}
	for _, boss := range validator.registry.Bosses {
		validator.owners[Prerequisite{Kind: PrerequisiteBoss, ID: PrerequisiteID(boss.ID)}] = boss.Level
	}
	for _, observation := range validator.registry.Observations {
		validator.owners[Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(observation.ID)}] = observation.Level
	}
	for _, level := range validator.registry.Levels {
		if level.Checkpoint != "" {
			validator.owners[Prerequisite{Kind: PrerequisiteCheckpoint, ID: PrerequisiteID(level.Checkpoint)}] = level.ID
		}
	}
	for _, document := range set.Levels {
		level := document.Level
		validator.unique("level", string(level.ID))
		validator.levels[level.ID] = document
		for _, task := range document.Tasks {
			validator.record(PrerequisiteReceipt, string(task.ID), level.ID)
		}
		for _, observation := range document.Observations {
			validator.record(PrerequisiteObservation, string(observation.ID), level.ID)
		}
		if level.Exit.Checkpoint != "" {
			validator.record(PrerequisiteCheckpoint, string(level.Exit.Checkpoint), level.ID)
		}
	}
	for _, boss := range set.Bosses {
		validator.record(PrerequisiteBoss, string(boss.ID), boss.Level)
	}
	if validator.mode == Complete {
		validator.check(len(set.Levels) == len(validator.registry.Levels) && len(set.Bosses) == len(validator.registry.Bosses), "complete campaign requires ten levels and two bosses")
		for _, registration := range validator.registry.Levels {
			_, exists := validator.levels[registration.ID]
			validator.missing(exists, "campaign", string(registration.ID))
		}
		// Canonical order keeps incomplete-inventory diagnostics deterministic.
		for _, task := range validator.registry.Tasks {
			validator.reference(Prerequisite{Kind: PrerequisiteReceipt, ID: PrerequisiteID(task.ID)})
		}
		for _, observation := range validator.registry.Observations {
			validator.reference(Prerequisite{Kind: PrerequisiteObservation, ID: PrerequisiteID(observation.ID)})
		}
		for _, level := range validator.registry.Levels {
			if level.Checkpoint != "" {
				validator.reference(Prerequisite{Kind: PrerequisiteCheckpoint, ID: PrerequisiteID(level.Checkpoint)})
			}
		}
		for _, boss := range validator.registry.Bosses {
			validator.reference(Prerequisite{Kind: PrerequisiteBoss, ID: PrerequisiteID(boss.ID)})
		}
		final := validator.levels[LevelClosingSeal].Level
		validator.check(final.Ending != nil, "complete campaign requires its sealed ending")
	}
}

func (validator *levelValidator) record(kind PrerequisiteKind, id string, level LocationID) {
	key := Prerequisite{Kind: kind, ID: PrerequisiteID(id)}
	owner, registered := validator.owners[key]
	validator.unique(string(kind), id)
	validator.missing(registered, "registry", id)
	validator.check(owner == level, "%s: invalid owning level %s", id, level)
	validator.present[key] = true
}

func (validator *levelValidator) reference(key Prerequisite) {
	if err := key.Validate(); err != nil {
		if validator.err == nil {
			validator.err = err
		}
		return
	}
	owner, registered := validator.owners[key]
	validator.missing(registered, "registry", string(key.ID))
	_, installed := validator.levels[owner]
	validator.missing(validator.present[key] || (registered && !installed && validator.mode == Incremental), "campaign", string(key.ID))
}

func (validator *levelValidator) prerequisites(requirements, minimum []Prerequisite) {
	seen := make(map[Prerequisite]bool, len(requirements))
	for _, requirement := range requirements {
		validator.check(!seen[requirement], "duplicate prerequisite %s", requirement.ID)
		seen[requirement] = true
		validator.reference(requirement)
	}
	for _, requirement := range minimum {
		validator.check(seen[requirement], "missing required %s prerequisite %s", requirement.Kind, requirement.ID)
	}
}

func (validator *levelValidator) level(document LevelDocument) {
	level := document.Level
	registration := LevelRegistration{}
	for _, candidate := range validator.registry.Levels {
		if candidate.ID == level.ID {
			registration = candidate
		}
	}
	validator.missing(registration.ID != "", "registry", string(level.ID))
	validator.check(document.SchemaVersion == LevelSchemaVersion && level.Order == registration.Order, "%s: invalid schema or order", level.ID)
	validator.check(level.LoadGroup == registration.LoadGroup, "%s: load_group must be level-<level-id>", level.ID)
	validator.check(len(level.Sections) >= minimumLevelSections && len(level.Sections) <= maximumLevelSections, "%s: requires two or three sections", level.ID)
	validator.texts(level.Name, PresentationID(level.Goal))
	validator.prerequisites(level.Prerequisites, nil)

	local := newLevelScope(validator, document)
	local.geometry()
	local.tasks()
	local.validateScenes()
	local.observations()
	local.exits(registration)
}

// levelScope indexes local references before checking any of them. A section,
// anchor or object cannot be satisfied by a record in another level.
type levelScope struct {
	validator *levelValidator
	document  LevelDocument
	sections  map[EncounterID]LevelSection
	objects   map[ObjectID]LevelObject
	anchors   map[AnchorID]Anchor
	scenes    map[string]LevelScene
}

func newLevelScope(validator *levelValidator, document LevelDocument) *levelScope {
	local := &levelScope{
		validator: validator, document: document,
		sections: make(map[EncounterID]LevelSection), objects: make(map[ObjectID]LevelObject),
		anchors: make(map[AnchorID]Anchor), scenes: make(map[string]LevelScene),
	}
	for _, section := range document.Level.Sections {
		validator.unique("section", string(section.ID))
		local.sections[section.ID] = section
	}
	for _, object := range document.Level.Objects {
		validator.unique("object", string(object.ID))
		local.objects[object.ID] = object
	}
	for _, anchor := range document.Level.SafeAnchors {
		validator.unique("anchor", string(anchor.ID))
		local.anchors[anchor.ID] = anchor
	}
	for _, scene := range document.Scenes {
		_, exists := local.scenes[scene.ID]
		validator.check(ValidCampaignID(scene.ID) && !exists, "invalid or duplicate scene %s", scene.ID)
		local.scenes[scene.ID] = scene
	}
	return local
}

func (local *levelScope) section(id EncounterID) LevelSection {
	section, exists := local.sections[id]
	local.validator.missing(exists, string(local.document.Level.ID), string(id))
	return section
}

func (local *levelScope) anchor(id AnchorID, section EncounterID) {
	anchor, exists := local.anchors[id]
	local.validator.missing(exists, string(section), string(id))
	local.validator.check(anchor.Encounter == section, "%s: anchor belongs to another section", id)
}

func (local *levelScope) object(id ObjectID, section EncounterID, role ObjectRole) {
	object, exists := local.objects[id]
	local.validator.missing(exists, string(section), string(id))
	local.validator.check(object.Section == section && (role == "" || object.Role == role), "%s: invalid object section or role", id)
}

func (local *levelScope) tasks() {
	validator := local.validator
	level := local.document.Level
	ids := make([]DeedID, 0, len(local.document.Tasks))
	for _, task := range local.document.Tasks {
		ids = append(ids, task.ID)
		local.section(task.Section)
		local.anchor(task.Anchor, task.Section)
		validator.check(task.ReceiptKey == task.ID, "%s: receipt key must equal task id", task.ID)
		validator.texts(task.Title, PresentationID(task.Objective), task.ReceiptText)
		for _, registered := range validator.registry.Tasks {
			if registered.ID == task.ID {
				validator.check(task.Kind == registered.Kind && task.Family == registered.Family, "%s: invalid kind or family", task.ID)
				validator.prerequisites(task.Prerequisites, registered.Prerequisites)
			}
		}
		bindings := make(map[ObjectRole]ObjectID, len(task.Bindings))
		for _, binding := range task.Bindings {
			_, exists := bindings[binding.Role]
			validator.check(!exists, "%s: duplicate role binding", task.ID)
			local.object(binding.Object, task.Section, binding.Role)
			bindings[binding.Role] = binding.Object
		}
		rule, required, optional := familyContract(task.Family)
		validator.check(rule != "" && task.Evidence == rule, "%s: invalid family evidence rule", task.ID)
		for _, role := range required {
			validator.missing(bindings[role] != "", string(task.ID), string(role))
		}
		for _, binding := range task.Bindings {
			validator.check(slices.Contains(required, binding.Role) || slices.Contains(optional, binding.Role), "%s: role outside family contract %s", task.ID, binding.Role)
		}
		if task.Family == FamilyWitnessedAct {
			validator.check(task.Timed != nil, "%s: missing timed tolerance", task.ID)
			if task.Timed != nil {
				validator.check(task.Timed.StampedTicks > 0 && task.Timed.ToleranceTicks >= 0 && task.Timed.ToleranceTicks < task.Timed.StampedTicks, "%s: invalid timed tolerance", task.ID)
			}
		} else {
			validator.check(task.Timed == nil, "%s: unexpected timed act", task.ID)
		}
		if task.Family == FamilyPassage {
			validator.check(task.Following != nil && (task.ID == TaskPassagePier || task.ID == TaskPassageGate), "%s: invalid Passage following", task.ID)
			if following := task.Following; following != nil {
				validator.check(following.Actor == bindings[RoleActor] && following.Gate == bindings[RoleGate] && following.Latch == bindings[RoleLatch] && following.Refuge == bindings[RoleRefuge], "%s: following must bind the Passage actor, gate, latch and refuge", task.ID)
			}
		} else {
			validator.check(task.Following == nil, "%s: following requires a Passage attempt", task.ID)
		}
	}
	validator.check(len(ids) == len(level.TaskIDs), "%s: task_ids differ from tasks", level.ID)
	seen := make(map[DeedID]bool, len(level.TaskIDs))
	for _, id := range level.TaskIDs {
		validator.check(!seen[id] && slices.Contains(ids, id), "%s: invalid or duplicate task_ids entry %s", level.ID, id)
		seen[id] = true
	}
}

func familyContract(family TaskFamily) (EvidenceRule, []ObjectRole, []ObjectRole) {
	switch family {
	case FamilyFreight:
		return EvidenceDelivery, []ObjectRole{RoleTrolley, RolePad, RoleTerminal}, []ObjectRole{RoleCrusher}
	case FamilyDeposit:
		return EvidenceContinuity, []ObjectRole{RolePaddle, RoleSwitch, RoleTerminal}, []ObjectRole{RoleFuse}
	case FamilyPassage:
		return EvidencePassage, []ObjectRole{RoleActor, RolePlate, RoleGate, RoleLatch, RoleRefuge, RoleTerminal}, []ObjectRole{RoleCrate}
	case FamilyWitnessedAct:
		return EvidenceTimedAct, []ObjectRole{RoleRecorder, RoleCamera, RoleTerminal}, nil
	case FamilyClosing:
		return EvidenceClosing, []ObjectRole{RoleTerminal}, nil
	default:
		return "", nil, nil
	}
}
