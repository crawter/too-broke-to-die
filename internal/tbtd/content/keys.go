// Copyright (C) 2026 crawter
// All rights reserved.

package content

// ObjectiveKey identifies an English objective entry, not free-text rules.
type ObjectiveKey PresentationID

// RejectionKey identifies an English refusal entry beside the raw rejection code.
type RejectionKey PresentationID

// StateKey identifies an English semantic-state entry shared by views and markers.
type StateKey PresentationID

const (
	ObjectiveDeliverFreight ObjectiveKey = "TXT-OBJECTIVE-DELIVER-FREIGHT"
	ObjectiveDepositGraft   ObjectiveKey = "TXT-OBJECTIVE-DEPOSIT-GRAFT"
	ObjectiveGuidePassage   ObjectiveKey = "TXT-OBJECTIVE-GUIDE-PASSAGE"
	ObjectiveWitnessAct     ObjectiveKey = "TXT-OBJECTIVE-WITNESS-ACT"
	ObjectiveInspect        ObjectiveKey = "TXT-OBJECTIVE-INSPECT"
	ObjectiveExit           ObjectiveKey = "TXT-OBJECTIVE-EXIT"
	ObjectiveClosing        ObjectiveKey = "TXT-OBJECTIVE-CLOSING"
)

const (
	RejectionRegenEvidence RejectionKey = "TXT-REASON-REGEN-EVIDENCE"
	RejectionPrerequisite  RejectionKey = "TXT-REASON-PREREQUISITE"
	RejectionActiveTicket  RejectionKey = "TXT-REASON-ACTIVE-TICKET"
	RejectionSealed        RejectionKey = "TXT-REASON-SEALED"
)

const (
	StatePending       StateKey = "TXT-STATE-PENDING"
	StateFailed        StateKey = "TXT-STATE-FAILED"
	StateSaved         StateKey = "TXT-STATE-SAVED"
	StateProtected     StateKey = "TXT-STATE-PROTECTED"
	StateExposed       StateKey = "TXT-STATE-EXPOSED"
	StateRefuge        StateKey = "TXT-STATE-REFUGE"
	StateEvidenceReady StateKey = "TXT-STATE-EVIDENCE-READY"
	StateWaiting       StateKey = "TXT-STATE-WAITING"
	StateFollowing     StateKey = "TXT-STATE-FOLLOWING"
	StateDeparting     StateKey = "TXT-STATE-DEPARTING"
	StateTelegraph     StateKey = "TXT-STATE-TELEGRAPH"
	StateActive        StateKey = "TXT-STATE-ACTIVE"
	StateRecovery      StateKey = "TXT-STATE-RECOVERY"
	StateDefeated      StateKey = "TXT-STATE-DEFEATED"
	StateSealed        StateKey = "TXT-STATE-SEALED"
)
