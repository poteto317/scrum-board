package kanban

import (
	"context"
	"maps"
	"slices"
	"time"
)

func (m *memoryRepo) limitsApply(ctx context.Context, projectID int64) bool {
	return limitedCaller(ctx) && m.limitedProject(projectID)
}

func (m *memoryRepo) limitedProject(id int64) bool { return m.memberCreatedProject(id) }

func (m *memoryRepo) memberCreatedProject(id int64) bool {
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

func (m *memoryRepo) checkUserAttachmentRoom(ctx context.Context, projectID, userID, add int64) error {
	if !m.limitsApply(ctx, projectID) {
		return nil
	}
	counted := func(project int64) bool {
		return slices.Contains(m.memberIDs()[userID], project) && m.limitedProject(project)
	}
	var used int64
	for _, a := range m.attachments {
		if a.userID != nil && *a.userID == userID && counted(m.cardProjectID(m.cards[a.ItemID])) {
			used += a.ByteSize
		}
	}
	for _, img := range m.projectAIChatImages {
		if img.meta.UserID == userID && counted(img.meta.ProjectID) {
			used += img.meta.ByteSize
		}
	}
	return fitsUserAttachments(used, add)
}

func (m *memoryRepo) dropExpiredChatImages(userID int64, keep []int64) {
	cutoff := expiredPendingCutoff(time.Now())
	maps.DeleteFunc(m.projectAIChatImages, func(id int64, img memoryProjectAIChatImage) bool {
		return !slices.Contains(keep, id) && img.meta.UserID == userID && img.meta.MessageID == nil && !img.meta.CreatedAt.After(cutoff)
	})
}
