package kanban

import (
	"errors"
	"time"
)

// Proposals of the project chat: the model never changes an item. Its proposal tools collect
// what it proposes; the proposals are stored with the answer, and the user applies one with a
// button (the screen then calls the item, column or recurring rule APIs with the user's own
// rights). This file is the model of a proposal and the rule of its state; storing it is
// ai_project_proposal_repo.go.

const (
	ProposalKindStatusChange       = "status_change"
	ProposalKindDescriptionEdit    = "description_edit"
	ProposalKindItemCreate         = "item_create"
	ProposalKindColumnCreate       = "column_create"
	ProposalKindRecurringCreate    = "recurring_create"
	ProposalKindRecurringSetEnabled = "recurring_set_enabled"

	// projectAIProposalKindCheck is the CHECK body for kind (no CONSTRAINT wrapper).
	// Keep database/init/001_schema.sql in sync manually.
	projectAIProposalKindCheck = `kind IN ('status_change', 'description_edit', 'item_create', 'recurring_create', 'recurring_set_enabled', 'recurring_delete', 'column_create')`
	ProposalKindRecurringDelete    = "recurring_delete"

	ProposalStatePending   = "pending"
	ProposalStateApplied   = "applied"
	ProposalStateDismissed = "dismissed"

	// maxProposalsPerQuestion is how many proposals one user message may bring (accepted ones only).
	maxProposalsPerQuestion = 5
)

// ErrProposalConflict: the requested change is not allowed from the proposal's current state.
var ErrProposalConflict = errors.New("project ai proposal conflict")

// ProjectAIProposalDraft is a proposal a tool accepted, not stored yet. The column and the
// item are the ones the tool resolved (ids); the names are for showing only
// (but the ColumnName of a column_create is the name of the column to create).
type ProjectAIProposalDraft struct {
	Kind            string
	ItemNumber      *int64
	ItemTitle       *string
	ColumnID        *int64
	ColumnName      *string
	Title           *string
	Description     *string
	BaseDescription *string
	RecurringName   *string
	Cron            *string
	Timezone        *string
	RecurringRuleID *int64
	TargetEnabled   *bool
	BaseEnabled     *bool
}

// ProjectAIProposal is a stored proposal. Like the messages it is always the caller's own: the
// owner is not part of the JSON.
type ProjectAIProposal struct {
	ID                int64     `json:"id"`
	MessageID         int64     `json:"messageId"`
	Kind              string    `json:"kind"`
	State             string    `json:"state"`
	ItemNumber        *int64    `json:"itemNumber,omitempty"`
	ItemTitle         *string   `json:"itemTitle,omitempty"`
	ColumnID          *int64    `json:"columnId,omitempty"`
	ColumnName        *string   `json:"columnName,omitempty"`
	Title             *string   `json:"title,omitempty"`
	Description       *string   `json:"description,omitempty"`
	BaseDescription        *string   `json:"baseDescription,omitempty"`
	RecurringName          *string   `json:"recurringName,omitempty"`
	Cron                   *string   `json:"cron,omitempty"`
	Timezone               *string   `json:"timezone,omitempty"`
	RecurringRuleID        *int64    `json:"recurringRuleId,omitempty"`
	CreatedItemNumber      *int64    `json:"createdItemNumber,omitempty"`
	CreatedRecurringRuleID *int64    `json:"createdRecurringRuleId,omitempty"`
	TargetEnabled          *bool     `json:"targetEnabled,omitempty"`
	BaseEnabled            *bool     `json:"baseEnabled,omitempty"`
	// SourceImageIDs are chat images from the turn's user message (item_create only).
	SourceImageIDs []int64   `json:"sourceImageIds,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// ProjectAIProposalChange is a requested change of a proposal's state. CreatedItemNumber is
// only given with ProposalStateApplied, to record the item an applied item_create made.
// CreatedRecurringRuleID records an applied recurring_create.
type ProjectAIProposalChange struct {
	State                  string
	CreatedItemNumber      *int64
	CreatedRecurringRuleID *int64
}

// proposalTransitionAllowed is the transition table of the design:
//
//	pending → applied (claim, no number)    pending → dismissed
//	applied → pending (release; only while no created item is recorded)
//	applied → applied + number (item_create only, once)
func proposalTransitionAllowed(current ProjectAIProposal, change ProjectAIProposalChange) bool {
	switch {
	case current.State == ProposalStatePending && change.State == ProposalStateApplied:
		return change.CreatedItemNumber == nil && change.CreatedRecurringRuleID == nil
	case current.State == ProposalStatePending && change.State == ProposalStateDismissed:
		return change.CreatedItemNumber == nil && change.CreatedRecurringRuleID == nil
	case current.State == ProposalStateApplied && change.State == ProposalStatePending:
		return change.CreatedItemNumber == nil && change.CreatedRecurringRuleID == nil &&
			current.CreatedItemNumber == nil && current.CreatedRecurringRuleID == nil
	case current.State == ProposalStateApplied && change.State == ProposalStateApplied:
		if change.CreatedItemNumber != nil && change.CreatedRecurringRuleID != nil {
			return false
		}
		if change.CreatedItemNumber != nil {
			return current.Kind == ProposalKindItemCreate && current.CreatedItemNumber == nil
		}
		if change.CreatedRecurringRuleID != nil {
			return current.Kind == ProposalKindRecurringCreate && current.CreatedRecurringRuleID == nil
		}
	}
	return false
}
