// Copyright (C) 2026 crawter
// All rights reserved.

package content

import (
	"context"
)

const (
	// ProductContentVersion separates campaign content from incompatible products.
	ProductContentVersion = "the-last-receipt-1"
	// LevelSchemaVersion is the authored level and boss document version.
	LevelSchemaVersion = 1
	// SharedLoadGroup contains resources used across levels.
	SharedLoadGroup LoadGroupID = "shared"
)

const (
	LevelLanternQuay       LocationID = "lantern-quay"
	LevelBrassStairs       LocationID = "brass-stairs"
	LevelTallyLoft         LocationID = "tally-loft"
	LevelPierNine          LocationID = "pier-nine"
	LevelCountingHouseGate LocationID = "counting-house-gate"
	LevelSutureAnnex       LocationID = "suture-annex"
	LevelDrownedPumps      LocationID = "drowned-pumps"
	LevelCountingHouseHall LocationID = "counting-house-hall"
	LevelVault             LocationID = "vault"
	LevelClosingSeal       LocationID = "closing-seal"
)

const (
	TaskFreightQuay   DeedID = "t-freight-quay"
	TaskDepositStairs DeedID = "t-deposit-stairs"
	TaskWitnessLoft   DeedID = "t-witness-loft"
	TaskPassagePier   DeedID = "t-passage-pier"
	TaskPassageGate   DeedID = "t-passage-gate"
	TaskFreightPumps  DeedID = "t-freight-pumps"
	TaskWitnessVault  DeedID = "t-witness-vault"
	TaskClosingSeal   DeedID = "t-closing-seal"
)

const (
	BossRook      EncounterID = "b-rook"
	BossInterlock EncounterID = "b-interlock"
	// EndingDisputeRegistered is the campaign's single sealed ending.
	EndingDisputeRegistered EndingID = "ending-dispute-registered"
)

const (
	ObservationLanternQuay       ObservationID = "o-lantern-quay-evidence"
	ObservationBrassStairs       ObservationID = "o-brass-stairs-evidence"
	ObservationTallyLoft         ObservationID = "o-tally-loft-evidence"
	ObservationPierNine          ObservationID = "o-pier-nine-evidence"
	ObservationCountingHouseGate ObservationID = "o-counting-house-gate-evidence"
	ObservationSutureAnnex       ObservationID = "o-suture-annex-evidence"
	ObservationDrownedPumps      ObservationID = "o-drowned-pumps-evidence"
	ObservationCountingHouseHall ObservationID = "o-counting-house-hall-evidence"
	ObservationVaultDocuments    ObservationID = "o-vault-documents"
	ObservationVaultDeclaration  ObservationID = "o-vault-declaration"
)

const (
	CheckpointLanternQuay       CheckpointID = "cp-lantern-quay-exit"
	CheckpointBrassStairs       CheckpointID = "cp-brass-stairs-exit"
	CheckpointTallyLoft         CheckpointID = "cp-tally-loft-exit"
	CheckpointPierNine          CheckpointID = "cp-pier-nine-exit"
	CheckpointCountingHouseGate CheckpointID = "cp-counting-house-gate-exit"
	CheckpointSutureAnnex       CheckpointID = "cp-suture-annex-exit"
	CheckpointDrownedPumps      CheckpointID = "cp-drowned-pumps-exit"
	CheckpointCountingHouseHall CheckpointID = "cp-counting-house-hall-exit"
	CheckpointVault             CheckpointID = "cp-vault-exit"
)

const (
	Evidence01 EvidenceID = "k01"
	Evidence02 EvidenceID = "k02"
	Evidence03 EvidenceID = "k03"
	Evidence04 EvidenceID = "k04"
	Evidence05 EvidenceID = "k05"
	Evidence06 EvidenceID = "k06"
	Evidence07 EvidenceID = "k07"
	Evidence08 EvidenceID = "k08"
	Evidence09 EvidenceID = "k09"
	Evidence10 EvidenceID = "k10"
	Evidence11 EvidenceID = "k11"
	Evidence12 EvidenceID = "k12"
	Evidence13 EvidenceID = "k13"
	Evidence14 EvidenceID = "k14"
	Evidence15 EvidenceID = "k15"
	Evidence16 EvidenceID = "k16"
	Evidence17 EvidenceID = "k17"
)

// Registry is the canonical inventory, independent of which files are installed.
// Each call to CanonicalRegistry owns all its slices, including nested slices.
type Registry struct {
	Levels       []LevelRegistration
	Tasks        []TaskRegistration
	Bosses       []BossRegistration
	Observations []ObservationRegistration
	Ending       EndingID
	Shared       LoadGroupID
}

// LevelRegistration fixes campaign order and the durable exit identity.
type LevelRegistration struct {
	ID         LocationID
	Order      int
	LoadGroup  LoadGroupID
	Checkpoint CheckpointID
}

// TaskRegistration fixes task ownership, family and minimum durable requirements.
// Receipt identities are exactly ID; closing uses FamilyClosing, not a service.
type TaskRegistration struct {
	ID            DeedID
	Level         LocationID
	Kind          TaskKind
	Family        TaskFamily
	Prerequisites []Prerequisite
}

// BossRegistration fixes victory ownership and minimum durable requirements.
// Victory identities are exactly ID.
type BossRegistration struct {
	ID            EncounterID
	Level         LocationID
	Prerequisites []Prerequisite
}

// ObservationRegistration fixes observation ownership and ordered evidence.
// ObservationVaultDocuments is completed by inspecting all three documents;
// ObservationVaultDeclaration is a separate safe interaction.
type ObservationRegistration struct {
	ID       ObservationID
	Level    LocationID
	Evidence []EvidenceID
}

// CanonicalRegistry returns the complete campaign identities, not authored levels.
func CanonicalRegistry(ctx context.Context) Registry {
	defer mon.Task()(&ctx)(nil)

	return Registry{
		Levels: []LevelRegistration{
			{ID: LevelLanternQuay, Order: 1, LoadGroup: "level-lantern-quay", Checkpoint: CheckpointLanternQuay},
			{ID: LevelBrassStairs, Order: 2, LoadGroup: "level-brass-stairs", Checkpoint: CheckpointBrassStairs},
			{ID: LevelTallyLoft, Order: 3, LoadGroup: "level-tally-loft", Checkpoint: CheckpointTallyLoft},
			{ID: LevelPierNine, Order: 4, LoadGroup: "level-pier-nine", Checkpoint: CheckpointPierNine},
			{ID: LevelCountingHouseGate, Order: 5, LoadGroup: "level-counting-house-gate", Checkpoint: CheckpointCountingHouseGate},
			{ID: LevelSutureAnnex, Order: 6, LoadGroup: "level-suture-annex", Checkpoint: CheckpointSutureAnnex},
			{ID: LevelDrownedPumps, Order: 7, LoadGroup: "level-drowned-pumps", Checkpoint: CheckpointDrownedPumps},
			{ID: LevelCountingHouseHall, Order: 8, LoadGroup: "level-counting-house-hall", Checkpoint: CheckpointCountingHouseHall},
			{ID: LevelVault, Order: 9, LoadGroup: "level-vault", Checkpoint: CheckpointVault},
			{ID: LevelClosingSeal, Order: 10, LoadGroup: "level-closing-seal"},
		},
		Tasks: []TaskRegistration{
			{ID: TaskFreightQuay, Level: LevelLanternQuay, Kind: TaskOrdinary, Family: FamilyFreight},
			{ID: TaskDepositStairs, Level: LevelBrassStairs, Kind: TaskOrdinary, Family: FamilyDeposit},
			{ID: TaskWitnessLoft, Level: LevelTallyLoft, Kind: TaskOrdinary, Family: FamilyWitnessedAct},
			{ID: TaskPassagePier, Level: LevelPierNine, Kind: TaskOrdinary, Family: FamilyPassage},
			{ID: TaskPassageGate, Level: LevelCountingHouseGate, Kind: TaskOrdinary, Family: FamilyPassage, Prerequisites: []Prerequisite{{Kind: PrerequisiteBoss, ID: PrerequisiteID(BossRook)}}},
			{ID: TaskFreightPumps, Level: LevelDrownedPumps, Kind: TaskOrdinary, Family: FamilyFreight},
			{ID: TaskWitnessVault, Level: LevelVault, Kind: TaskOrdinary, Family: FamilyWitnessedAct},
			{ID: TaskClosingSeal, Level: LevelClosingSeal, Kind: TaskClosing, Family: FamilyClosing, Prerequisites: []Prerequisite{
				{Kind: PrerequisiteBoss, ID: PrerequisiteID(BossInterlock)},
				{Kind: PrerequisiteObservation, ID: PrerequisiteID(ObservationVaultDeclaration)},
			}},
		},
		Bosses: []BossRegistration{
			{ID: BossRook, Level: LevelCountingHouseGate, Prerequisites: []Prerequisite{
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskFreightQuay)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskDepositStairs)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskWitnessLoft)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskPassagePier)},
			}},
			{ID: BossInterlock, Level: LevelClosingSeal, Prerequisites: []Prerequisite{
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskFreightQuay)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskDepositStairs)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskWitnessLoft)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskPassagePier)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskPassageGate)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskFreightPumps)},
				{Kind: PrerequisiteReceipt, ID: PrerequisiteID(TaskWitnessVault)},
				{Kind: PrerequisiteObservation, ID: PrerequisiteID(ObservationVaultDocuments)},
			}},
		},
		Observations: []ObservationRegistration{
			{ID: ObservationLanternQuay, Level: LevelLanternQuay, Evidence: []EvidenceID{Evidence01, Evidence02}},
			{ID: ObservationBrassStairs, Level: LevelBrassStairs, Evidence: []EvidenceID{Evidence03, Evidence04}},
			{ID: ObservationTallyLoft, Level: LevelTallyLoft, Evidence: []EvidenceID{Evidence05, Evidence06}},
			{ID: ObservationPierNine, Level: LevelPierNine, Evidence: []EvidenceID{Evidence07, Evidence08}},
			{ID: ObservationCountingHouseGate, Level: LevelCountingHouseGate, Evidence: []EvidenceID{Evidence09}},
			{ID: ObservationSutureAnnex, Level: LevelSutureAnnex, Evidence: []EvidenceID{Evidence10, Evidence11}},
			{ID: ObservationDrownedPumps, Level: LevelDrownedPumps, Evidence: []EvidenceID{Evidence12, Evidence13}},
			{ID: ObservationCountingHouseHall, Level: LevelCountingHouseHall, Evidence: []EvidenceID{Evidence14}},
			{ID: ObservationVaultDocuments, Level: LevelVault, Evidence: []EvidenceID{Evidence15, Evidence16}},
			{ID: ObservationVaultDeclaration, Level: LevelVault, Evidence: []EvidenceID{Evidence17}},
		},
		Ending: EndingDisputeRegistered,
		Shared: SharedLoadGroup,
	}
}
