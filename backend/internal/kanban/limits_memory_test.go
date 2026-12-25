package kanban

import (
	"context"
	"slices"
)

func (m *memoryRepo) limitsApply(ctx context.Context, projectID int64) bool {
	return limitedCaller(ctx) && m.limitedProject(projectID)
}

func (m *memoryRepo) limitedProject(id int64) bool {
	return slices.ContainsFunc(m.projects, func(p Project) bool {
		return p.ID == id && p.CreatedByUserID != nil && slices.ContainsFunc(m.users, func(u User) bool {
			return u.ID == *p.CreatedByUserID && u.Role != RoleAdmin
		})
	})
}

func (m *memoryRepo) checkRecurringRuleRoom(ctx context.Context, projectID int64) error {
	if !m.limitsApply(ctx, projectID) {
		return nil
	}
	count := 0
	for _, rule := range m.recurringRules {
		if rule.ProjectID == projectID {
			count++
		}
	}
	return roomForOne(count, maxRecurringRulesPerProject, ErrRecurringRuleLimit)
}

func (m *memoryRepo) checkItemRoom(ctx context.Context, projectID int64) error {
	if !m.limitsApply(ctx, projectID) {
		return nil
	}
	count := 0
	for _, c := range m.cards {
		if m.cardProjectID(c) == projectID {
			count++
		}
	}
	return roomForOne(count, maxItemsPerProject, ErrItemLimit)
}
