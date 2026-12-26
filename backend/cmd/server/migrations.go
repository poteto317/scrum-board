package main

import (
	"context"
	"fmt"

	"scrumboard/internal/kanban"
)

// migrationStep is one startup migration. name is the method it calls, so a log line leads to the code.
type migrationStep struct {
	name string
	run  func(context.Context) error
}

// migrationSteps lists the startup migrations in the order they must run. Add a new one after
// everything it depends on, and to startupOrder in migrations_test.go.
func migrationSteps(repo kanban.MySQLRepository, getenv func(string) string) []migrationStep {
	return []migrationStep{
		{"RenameCardTablesToItems", repo.RenameCardTablesToItems},
		// L-791: rename columns before Initialize* so CREATE IF NOT EXISTS / app SQL see item_* names.
		{"RenameCardColumnsToItems", repo.RenameCardColumnsToItems},
		{"InitializeItemPositions", repo.InitializeItemPositions},
		{"InitializeItemOffsetY", repo.InitializeItemOffsetY},
		// Projects exist before active_project_id is seeded inside board settings.
		{"InitializeProjects", repo.InitializeProjects},
		{"InitializeProjectTechDocs", repo.InitializeProjectTechDocs},
		{"InitializeSprints", repo.InitializeSprints},
		{"InitializeRecurringRules", repo.InitializeRecurringRules},
		{"InitializeColumnScopes", repo.InitializeColumnScopes},
		{"InitializeCoverageRecords", repo.InitializeCoverageRecords},
		{"InitializeCodeLineRecords", repo.InitializeCodeLineRecords},
		{"InitializePerfRecords", repo.InitializePerfRecords},
		{"InitializeBoardSettings", repo.InitializeBoardSettings},
		{"InitializeBacklogPositions", repo.InitializeBacklogPositions},
		{"InitializePRLinks", repo.InitializePRLinks},
		{"InitializeRelatedItems", repo.InitializeRelatedItems},
		{"InitializeLabels", repo.InitializeLabels},
		{"InitializeLabelProjects", repo.InitializeLabelProjects},
		{"InitializeNumbers", repo.InitializeNumbers},
		// Assignee column must exist before history baseline scans cardFields.
		{"InitializeAssignee", repo.InitializeAssignee},
		{"InitializeCloseReason", repo.InitializeCloseReason},
		{"InitializeDueAt", repo.InitializeDueAt},
		{"InitializeDeletedAt", repo.InitializeDeletedAt},
		// After InitializeDeletedAt: the indexes include items.deleted_at.
		{"InitializeItemSearchIndexes", repo.InitializeItemSearchIndexes},
		{"InitializeSolution", repo.InitializeSolution},
		{"InitializeFavorite", repo.InitializeFavorite},
		{"InitializeArchive", repo.InitializeArchive},
		{"InitializeHistory", repo.InitializeHistory},
		{"InitializeCommandTemplates", repo.InitializeCommandTemplates},
		{"InitializeItemTemplates", repo.InitializeItemTemplates},
		{"InitializeRoadmapNodes", repo.InitializeRoadmapNodes},
		{"InitializeItemCommandTemplates", repo.InitializeItemCommandTemplates},
		{"InitializeListFilter", repo.InitializeListFilter},
		{"InitializeHeaderMenu", repo.InitializeHeaderMenu},
		{"InitializeWeeklyReports", repo.InitializeWeeklyReports},
		{"InitializeComments", repo.InitializeComments},
		{"InitializeAIChat", repo.InitializeAIChat},
		{"InitializeUsers", repo.InitializeUsers},
		// References both projects and users.
		{"InitializeProjectMembers", repo.InitializeProjectMembers},
		{"InitializeProjectInvitations", repo.InitializeProjectInvitations},
		{"InitializeUserActiveProjects", repo.InitializeUserActiveProjects},
		{"InitializeUserHiddenProjects", repo.InitializeUserHiddenProjects},
		{"InitializeUserAIDailyUsage", repo.InitializeUserAIDailyUsage},
		{"InitializeAISelfSignUpUsage", repo.InitializeAISelfSignUpUsage},
		{"InitializeUserSignups", repo.InitializeUserSignups},
		{"InitializeTrialUsers", repo.InitializeTrialUsers},
		// Hands out the shared list filter and header menu to the members.
		{"InitializeUserViewSettings", repo.InitializeUserViewSettings},
		// project_ai_messages references users: it cannot be part of InitializeAIChat, which runs before InitializeUsers.
		{"InitializeProjectAIChat", repo.InitializeProjectAIChat},
		// Gives the shared columns to the projects: the list filters and the AI proposals follow them.
		{"InitializeColumnProjects", repo.InitializeColumnProjects},
		{"InitializeSessions", repo.InitializeSessions},
		{"InitializeUserAPIKeys", repo.InitializeUserAPIKeys},
		{"InitializeSecurityAuditEvents", repo.InitializeSecurityAuditEvents},
		{"EnsureSessionIDsHashed", repo.EnsureSessionIDsHashed},
		{"InitializeItemACL", repo.InitializeItemACL},
		{"InitializeItemAttachments", repo.InitializeItemAttachments},
		{"InitializeBoardRevision", repo.InitializeBoardRevision},
		{"SeedAdminFromEnv", func(ctx context.Context) error { return repo.SeedAdminFromEnv(ctx, getenv) }},
	}
}

// runMigrations runs steps in order and stops at the first failure, naming the step in the error.
func runMigrations(ctx context.Context, steps []migrationStep) error {
	for _, step := range steps {
		if err := step.run(ctx); err != nil {
			return fmt.Errorf("migration %s: %w", step.name, err)
		}
	}
	return nil
}
