package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	toolListRecurringRules      = "list_recurring_rules"
	toolProposeRecurringCreate  = "propose_recurring_create"
	toolProposeRecurringSetEn   = "propose_recurring_set_enabled"
	toolProposeRecurringDelete  = "propose_recurring_delete"
)

type recurringCreateInput struct {
	Name        *string `json:"name"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Cron        *string `json:"cron"`
	Timezone    *string `json:"timezone"`
	ColumnName  *string `json:"columnName"`
}

type recurringSetEnabledInput struct {
	ID      *float64 `json:"id"`
	Enabled *bool    `json:"enabled"`
}

type recurringDeleteInput struct {
	ID *float64 `json:"id"`
}

func (e *projectToolExecutor) listRecurringRules(ctx context.Context) (string, error) {
	rules, err := e.repo.ListRecurringRules(ctx, e.projectID)
	if err != nil {
		return "", err
	}
	e.recurringRulesListed = true
	e.recurringRulesByID = map[int64]RecurringRule{}
	out := make([]map[string]any, 0, len(rules))
	for _, rule := range rules {
		e.recurringRulesByID[rule.ID] = rule
		entry := map[string]any{
			"id": rule.ID, "name": rule.Name, "title": rule.Title, "cron": rule.Cron,
			"timezone": rule.Timezone, "enabled": rule.Enabled, "columnId": rule.ColumnID,
		}
		if rule.LastFiredAt != nil {
			entry["lastFiredAt"] = rule.LastFiredAt.UTC().Format(time.RFC3339Nano)
		}
		out = append(out, entry)
	}
	return toolJSON(map[string]any{"rules": out}), nil
}

func (e *projectToolExecutor) recurringCreateProposal(raw json.RawMessage) (ProjectAIProposalDraft, string, error) {
	var in recurringCreateInput
	if !decodeToolInput(raw, &in) || in.Name == nil || in.Title == nil || in.Cron == nil {
		return ProjectAIProposalDraft{}, toolErrInvalidInput, nil
	}
	columnName := todoColumnName
	if in.ColumnName != nil {
		columnName = strings.TrimSpace(*in.ColumnName)
	}
	column, ok := columnByName(e.columns, columnName)
	if !ok {
		return ProjectAIProposalDraft{}, toolErrRecurringInvalid, nil
	}
	desc := ""
	if in.Description != nil {
		desc = *in.Description
	}
	tz := ""
	if in.Timezone != nil {
		tz = *in.Timezone
	}
	fields, err := prepareRecurringCreate(RecurringRuleInput{
		Name: *in.Name, Title: *in.Title, Description: desc, Cron: *in.Cron, Timezone: tz, ColumnID: column.ID,
	})
	if err != nil {
		if errors.Is(err, ErrRecurring) || errors.Is(err, ErrColumn) {
			return ProjectAIProposalDraft{}, toolErrRecurringInvalid, nil
		}
		return ProjectAIProposalDraft{}, "", err
	}
	return ProjectAIProposalDraft{
		Kind: ProposalKindRecurringCreate, RecurringName: ptrTo(fields.Name), Title: ptrTo(fields.Title),
		Description: ptrTo(fields.Description), Cron: ptrTo(fields.Cron), Timezone: ptrTo(fields.Timezone),
		ColumnID: ptrTo(column.ID), ColumnName: ptrTo(column.Name),
	}, "", nil
}

func (e *projectToolExecutor) recurringSetEnabledProposal(raw json.RawMessage) (ProjectAIProposalDraft, string, error) {
	var in recurringSetEnabledInput
	if !decodeToolInput(raw, &in) || in.ID == nil || in.Enabled == nil {
		return ProjectAIProposalDraft{}, toolErrInvalidInput, nil
	}
	id, ok := wholeNumber(*in.ID)
	if !ok || id <= 0 {
		return ProjectAIProposalDraft{}, toolErrInvalidInput, nil
	}
	rule, problem := e.recurringRuleForProposal(id)
	if problem != "" {
		return ProjectAIProposalDraft{}, problem, nil
	}
	if rule.Enabled == *in.Enabled {
		return ProjectAIProposalDraft{}, toolErrRecurringSameEnabled, nil
	}
	return ProjectAIProposalDraft{
		Kind: ProposalKindRecurringSetEnabled, RecurringRuleID: ptrTo(rule.ID),
		RecurringName: ptrTo(rule.Name), Title: ptrTo(rule.Title), TargetEnabled: in.Enabled,
		BaseEnabled: ptrTo(rule.Enabled),
	}, "", nil
}

func (e *projectToolExecutor) recurringDeleteProposal(raw json.RawMessage) (ProjectAIProposalDraft, string, error) {
	var in recurringDeleteInput
	if !decodeToolInput(raw, &in) || in.ID == nil {
		return ProjectAIProposalDraft{}, toolErrInvalidInput, nil
	}
	id, ok := wholeNumber(*in.ID)
	if !ok || id <= 0 {
		return ProjectAIProposalDraft{}, toolErrInvalidInput, nil
	}
	rule, problem := e.recurringRuleForProposal(id)
	if problem != "" {
		return ProjectAIProposalDraft{}, problem, nil
	}
	return ProjectAIProposalDraft{
		Kind: ProposalKindRecurringDelete, RecurringRuleID: ptrTo(rule.ID),
		RecurringName: ptrTo(rule.Name), Title: ptrTo(rule.Title),
	}, "", nil
}

func (e *projectToolExecutor) recurringRuleForProposal(id int64) (RecurringRule, string) {
	if !e.recurringRulesListed || e.recurringRulesByID == nil {
		return RecurringRule{}, toolErrRecurringNotListed
	}
	rule, ok := e.recurringRulesByID[id]
	if !ok || rule.ProjectID != e.projectID {
		return RecurringRule{}, toolErrRecurringNotFound
	}
	return rule, ""
}

// recurringToolsDescription suffix for project chat tools that touch recurring rules.
func recurringToolsDescription() string {
	return " 繰り返しルールは常にこのプロジェクト（URL のプロジェクト）だけ。横断検索がオンでも他プロジェクトの繰り返しは見えない。"
}