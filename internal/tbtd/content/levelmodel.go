// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
	"strings"
)

// Complete requires the full level campaign and every reference to resolve.
const Complete Mode = 2

// PrerequisiteKind selects the durable namespace in which ID must be committed.
type PrerequisiteKind string

const (
	PrerequisiteReceipt     PrerequisiteKind = "receipt"
	PrerequisiteBoss        PrerequisiteKind = "boss"
	PrerequisiteObservation PrerequisiteKind = "observation"
	PrerequisiteCheckpoint  PrerequisiteKind = "checkpoint"
)

// Prerequisite requires a committed identity, never an in-flight proposal.
type Prerequisite struct {
	Kind PrerequisiteKind `json:"kind"`
	ID   PrerequisiteID   `json:"id"`
}

// Validate checks the discriminant and identity shape, not registry membership.
func (requirement Prerequisite) Validate() error {
	var prefix string
	switch requirement.Kind {
	case PrerequisiteReceipt:
		prefix = "t-"
	case PrerequisiteBoss:
		prefix = "b-"
	case PrerequisiteObservation:
		prefix = "o-"
	case PrerequisiteCheckpoint:
		prefix = "cp-"
	default:
		return ErrInvalid.New("unknown prerequisite kind %q", requirement.Kind)
	}
	id := string(requirement.ID)
	if !ValidCampaignID(id) || !strings.HasPrefix(id, prefix) || len(id) <= len(prefix) {
		return ErrInvalid.New("invalid %s prerequisite %q", requirement.Kind, id)
	}
	return nil
}

// PrerequisiteSet separates the retained deed fields from durable observations
// and checkpoints. Prerequisites maps to Deed.Prerequisites, Defeated to
// Deed.Defeated; campaign assembly owns adding the other durable requirements.
type PrerequisiteSet struct {
	Prerequisites []DeedID
	Defeated      []EncounterID
	Observations  []ObservationID
	Checkpoints   []CheckpointID
}

// SplitPrerequisites preserves identities and authored order in each namespace.
// Malformed kinds or IDs fail without returning a partially converted set.
func SplitPrerequisites(ctx context.Context, requirements []Prerequisite) (_ PrerequisiteSet, err error) {
	defer mon.Task()(&ctx)(&err)

	var result PrerequisiteSet
	for _, requirement := range requirements {
		if err = requirement.Validate(); err != nil {
			return PrerequisiteSet{}, err
		}
		switch requirement.Kind {
		case PrerequisiteReceipt:
			result.Prerequisites = append(result.Prerequisites, DeedID(requirement.ID))
		case PrerequisiteBoss:
			result.Defeated = append(result.Defeated, EncounterID(requirement.ID))
		case PrerequisiteObservation:
			result.Observations = append(result.Observations, ObservationID(requirement.ID))
		case PrerequisiteCheckpoint:
			result.Checkpoints = append(result.Checkpoints, CheckpointID(requirement.ID))
		}
	}
	return result, nil
}

// TaskKind distinguishes ordinary services from the closing certification.
type TaskKind string

const (
	TaskOrdinary TaskKind = "ordinary"
	TaskClosing  TaskKind = "closing"
)

// TaskFamily carries retained service codes. END is closing, not a service family.
type TaskFamily string

const (
	FamilyFreight      TaskFamily = "SUP"
	FamilyDeposit      TaskFamily = "UTL"
	FamilyPassage      TaskFamily = "RES"
	FamilyWitnessedAct TaskFamily = "PRV"
	FamilyClosing      TaskFamily = "END"
)

// EvidenceRule selects a retained service evidence contract.
type EvidenceRule string

const (
	EvidenceDelivery   EvidenceRule = "delivery"
	EvidenceContinuity EvidenceRule = "continuity"
	EvidencePassage    EvidenceRule = "passage"
	EvidenceTimedAct   EvidenceRule = "timed-act"
	EvidenceClosing    EvidenceRule = "closing"
)

// LevelSet contains authored input, not a validated or immutable snapshot.
// LoadLevels and reference validation own discovery and boundary checks.
type LevelSet struct {
	ContentVersion string          `json:"content_version"`
	Levels         []LevelDocument `json:"levels"`
	Bosses         []BossSpec      `json:"bosses"`
}

// LevelDocument is content/data/levels/<level-id>.json.
type LevelDocument struct {
	SchemaVersion int               `json:"schema_version"`
	Level         Level             `json:"level"`
	Tasks         []TaskSpec        `json:"tasks"`
	Observations  []ObservationSpec `json:"observations"`
	Scenes        []LevelScene      `json:"scenes"`
}

// Level defines an ordered route and its registry-owned content identities.
type Level struct {
	ID            LocationID     `json:"id"`
	Order         int            `json:"order"`
	Name          PresentationID `json:"name"`
	Goal          ObjectiveKey   `json:"goal"`
	LoadGroup     LoadGroupID    `json:"load_group"`
	Prerequisites []Prerequisite `json:"prerequisites"`
	Sections      []LevelSection `json:"sections"`
	Objects       []LevelObject  `json:"objects"`
	SafeAnchors   []Anchor       `json:"safe_anchors"`
	Links         []SectionLink  `json:"links"`
	TaskIDs       []DeedID       `json:"task_ids"`
	Boss          EncounterID    `json:"boss,omitempty"`
	Exit          LevelExit      `json:"exit"`
	Ending        *LevelEnding   `json:"ending,omitempty"`
}

// LevelSection is a physically bounded part of a route, not an authoring label.
type LevelSection struct {
	ID         EncounterID       `json:"id"`
	Name       PresentationID    `json:"name"`
	Risk       PresentationID    `json:"risk"`
	Geometry   SectionGeometry   `json:"geometry"`
	Placements []ActorPlacement  `json:"placements"`
	Enemies    []EnemyPlacement  `json:"enemies,omitempty"`
	Pickups    []PickupPlacement `json:"pickups,omitempty"`
	Gates      []RouteGate       `json:"gates"`
	Recovery   []RecoveryPoint   `json:"recovery"`
}

// SectionGeometry uses world pixels, with Y increasing upward. Hazards reuse
// BayHazard's millisecond timing windows and safe Waiting rectangle.
type SectionGeometry struct {
	Bounds    Rect            `json:"bounds"`
	Floor     Rect            `json:"floor"`
	Solids    []Rect          `json:"solids"`
	OneWay    []Rect          `json:"one_way"`
	Lethal    []Rect          `json:"lethal"`
	Hazards   []BayHazard     `json:"hazards"`
	Features  []BayFeature    `json:"features"`
	Colliders []BayCollider   `json:"colliders"`
	Routes    []RequiredRoute `json:"routes"`
}

// LevelObject places an existing role without adding an evidence-limb binding.
type LevelObject struct {
	ID           ObjectID       `json:"id"`
	Section      EncounterID    `json:"section"`
	Role         ObjectRole     `json:"role"`
	Position     GeometryPoint  `json:"position"`
	Bounds       Rect           `json:"bounds"`
	Presentation PresentationID `json:"presentation"`
	State        StateKey       `json:"state,omitempty"`
}

// RoleBinding assigns an existing service role to one authored object.
type RoleBinding struct {
	Role   ObjectRole `json:"role"`
	Object ObjectID   `json:"object"`
}

// TaskSpec describes one non-repeatable certification. ReceiptKey equals ID.
// Timed is required for a timed act; Following is valid only for Passage.
type TaskSpec struct {
	ID            DeedID            `json:"id"`
	Kind          TaskKind          `json:"kind"`
	Family        TaskFamily        `json:"family"`
	Section       EncounterID       `json:"section"`
	Anchor        AnchorID          `json:"anchor"`
	Title         PresentationID    `json:"title"`
	Objective     ObjectiveKey      `json:"objective"`
	Bindings      []RoleBinding     `json:"bindings"`
	Prerequisites []Prerequisite    `json:"prerequisites"`
	Evidence      EvidenceRule      `json:"evidence"`
	ReceiptKey    DeedID            `json:"receipt_key"`
	ReceiptText   PresentationID    `json:"receipt_text"`
	Timed         *TimedTolerance   `json:"timed,omitempty"`
	Following     *PassageFollowing `json:"following,omitempty"`
}

// TimedTolerance compares the measured interval to the equipment's stamped
// interval in deterministic ticks, without certifying a document's truth.
type TimedTolerance struct {
	StampedTicks   int `json:"stamped_ticks"`
	ToleranceTicks int `json:"tolerance_ticks"`
}

// PassageFollowing binds movement to an active attempt, actor and latched gate.
// Attempt identity is runtime state and is never authored or restored here.
type PassageFollowing struct {
	Actor  ObjectID `json:"actor"`
	Gate   ObjectID `json:"gate"`
	Latch  ObjectID `json:"latch"`
	Refuge ObjectID `json:"refuge"`
}

// PlacementState deliberately excludes following; authored departures are not escorts.
type PlacementState string

const (
	PlacementPlaced    PlacementState = "placed"
	PlacementWaiting   PlacementState = "waiting"
	PlacementDeparting PlacementState = "departing"
)

// ActorPlacement places a noncombatant without enabling attacks, following or
// pathfinding. Destination is the safe anchor of an off-screen departure.
type ActorPlacement struct {
	Actor       ObjectID       `json:"actor"`
	Position    GeometryPoint  `json:"position"`
	State       PlacementState `json:"state"`
	Destination AnchorID       `json:"destination,omitempty"`

	// DepartureLatch binds an off-screen placement to a completed weighted hold.
	DepartureLatch ObjectID `json:"departure_latch,omitempty"`
}

// EnemyKind selects an ordinary combat contract, independently of actor identity.
type EnemyKind string

const (
	EnemyMelee  EnemyKind = "melee"
	EnemyRanged EnemyKind = "ranged"
)

// EnemyPlacement explicitly enables ordinary combat for an actor at Bounds.
// Melee selects the retained approach, strike telegraph, attack and recovery;
// ranged selects the retained distance-maintaining projectile contract.
// Noncombatants belong in ActorPlacement, not in this collection.
type EnemyPlacement struct {
	Actor  ObjectID  `json:"actor"`
	Kind   EnemyKind `json:"kind"`
	Bounds Rect      `json:"bounds"`
}

// PickupKind selects a retained pickup effect, never an authored health amount.
type PickupKind string

const (
	PickupMedical PickupKind = "medical"
)

// PickupPlacement places a marked single-use pickup without runtime collection
// state. Medical pickups retain the simulation's +25 healing and 100-health cap.
type PickupPlacement struct {
	ID     ObjectID   `json:"id"`
	Kind   PickupKind `json:"kind"`
	Bounds Rect       `json:"bounds"`
}

// RouteGate opens only on committed prerequisites, not proposed evidence.
type RouteGate struct {
	Object        ObjectID       `json:"object"`
	Bounds        Rect           `json:"bounds"`
	Prerequisites []Prerequisite `json:"prerequisites"`
}

// RouteAction identifies required movement that needs a declared recovery point.
type RouteAction string

const (
	RouteGap   RouteAction = "gap"
	RouteThrow RouteAction = "throw"
)

// RequiredRoute links a required action feature to its safe recovery anchor.
type RequiredRoute struct {
	Feature  string      `json:"feature"`
	Action   RouteAction `json:"action"`
	Recovery AnchorID    `json:"recovery"`
}

// RecoveryMethod selects retained recovery, subject to evidence protection.
type RecoveryMethod string

const (
	RecoveryRetrieve   RecoveryMethod = "retrieve"
	RecoveryRegenerate RecoveryMethod = "regenerate"
	RecoveryReset      RecoveryMethod = "reset"
)

// RecoveryPoint declares safe retrieval, regeneration or attempt reset access.
type RecoveryPoint struct {
	Anchor  AnchorID         `json:"anchor"`
	Bounds  Rect             `json:"bounds"`
	Methods []RecoveryMethod `json:"methods"`
}

// SectionLink connects two local sections through a region and safe destination.
type SectionLink struct {
	From          EncounterID    `json:"from"`
	To            EncounterID    `json:"to"`
	Region        Rect           `json:"region"`
	Anchor        AnchorID       `json:"anchor"`
	Prerequisites []Prerequisite `json:"prerequisites"`
}

// LevelExit proposes the destination checkpoint and required observations together.
// Interaction is optional for a region exit. The final level has no NextLevel.
type LevelExit struct {
	Section       EncounterID     `json:"section"`
	Region        Rect            `json:"region"`
	Interaction   ObjectID        `json:"interaction,omitempty"`
	NextLevel     LocationID      `json:"next_level,omitempty"`
	NextAnchor    AnchorID        `json:"next_anchor,omitempty"`
	Checkpoint    CheckpointID    `json:"checkpoint,omitempty"`
	Prerequisites []Prerequisite  `json:"prerequisites"`
	Observations  []ObservationID `json:"observations"`
}

// LevelEnding seals mutation when its closing certification is acknowledged.
type LevelEnding struct {
	ID      EndingID       `json:"id"`
	Closing DeedID         `json:"closing"`
	Text    PresentationID `json:"text"`
	Scene   string         `json:"scene"`
}

// ObservationRecording selects how a completed inspection is proposed for saving.
// Explicit recording also permits an atomic level exit to carry the inspection.
type ObservationRecording string

const (
	ObservationRecordExplicit        ObservationRecording = ""
	ObservationRecordAfterInspection ObservationRecording = "after-inspection"
)

// ObservationSpec records ordered evidence after all its scenes are inspected.
// Key equals ID. Inspection is safe, readable without sound, and rereadable;
// a committed observation permits skipping its scenes on replay.
type ObservationSpec struct {
	ID            ObservationID        `json:"id"`
	Key           ObservationID        `json:"key"`
	Section       EncounterID          `json:"section"`
	Title         PresentationID       `json:"title"`
	Evidence      []EvidenceID         `json:"evidence"`
	Scenes        []string             `json:"scenes"`
	Prerequisites []Prerequisite       `json:"prerequisites"`
	Recording     ObservationRecording `json:"recording,omitempty"`
}

// SceneTriggerKind selects a level-world event, not a persisted dialogue unit.
type SceneTriggerKind string

const (
	TriggerSectionEntered       SceneTriggerKind = "section-entered"
	TriggerRegionEntered        SceneTriggerKind = "region-entered"
	TriggerInteractionCompleted SceneTriggerKind = "interaction-completed"
	TriggerLimbRemoved          SceneTriggerKind = "limb-removed"
	TriggerLimbReplaced         SceneTriggerKind = "limb-replaced"
	TriggerReceiptCommitted     SceneTriggerKind = "receipt-committed"
	TriggerObservationRecorded  SceneTriggerKind = "observation-recorded"
)

// TriggerReceiptRegenerated requires completed regrowth and a saved receipt.
const TriggerReceiptRegenerated SceneTriggerKind = "receipt-regenerated"

// SceneTrigger carries only the reference relevant to Kind, plus its section.
type SceneTrigger struct {
	Kind        SceneTriggerKind `json:"kind"`
	Section     EncounterID      `json:"section"`
	Region      *Rect            `json:"region,omitempty"`
	Object      ObjectID         `json:"object,omitempty"`
	Receipt     DeedID           `json:"receipt,omitempty"`
	Observation ObservationID    `json:"observation,omitempty"`
}

// SceneUnitKind distinguishes dialogue, documents, evidence and subjective captions.
type SceneUnitKind string

const (
	UnitDialogue SceneUnitKind = "dialogue"
	UnitDocument SceneUnitKind = "document"
	UnitEvidence SceneUnitKind = "evidence"
	UnitCaption  SceneUnitKind = "caption"
)

// LevelScene is a transient ordered presentation tied to level-world events.
// Observation associates safe replay skipping with a committed observation.
type LevelScene struct {
	ID          string           `json:"id"`
	Trigger     SceneTrigger     `json:"trigger"`
	Observation ObservationID    `json:"observation,omitempty"`
	Units       []LevelSceneUnit `json:"units"`

	// Departures complete authored off-screen placements after first inspection,
	// never while rereading the scene or while a presentation unit is open.
	Departures []ObjectID `json:"departures,omitempty"`

	// Checkpoint saves a reached safe anchor after a normal interaction scene.
	// It is separate from an observation: each requests one exact transaction.
	Checkpoint AnchorID `json:"checkpoint,omitempty"`
}

// LevelSceneUnit references English text rather than embedding rendered prose.
// Dialogue requires Speaker; captions require Perceiver (an uppercase CHR- ID).
type LevelSceneUnit struct {
	ID        string         `json:"id"`
	Kind      SceneUnitKind  `json:"kind"`
	Text      PresentationID `json:"text"`
	Speaker   string         `json:"speaker,omitempty"`
	Perceiver string         `json:"perceiver,omitempty"`
	Evidence  EvidenceID     `json:"evidence,omitempty"`

	// Arrivals place authored actors when this unit first opens, never on reread.
	Arrivals []ObjectID `json:"arrivals,omitempty"`
}
