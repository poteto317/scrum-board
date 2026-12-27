package kanban

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"
)

// resolveActiveProjectID returns raw when that project exists.
// Otherwise it returns the project with the lowest position, breaking ties by id.
// An empty list resolves to 0. The lookup does not depend on the display name.
func resolveActiveProjectID(raw int64, projects []Project) int64 {
	if raw > 0 && projectIDExists(projects, raw) {
		return raw
	}
	if len(projects) == 0 {
		return 0
	}
	best := projects[0]
	for _, p := range projects[1:] {
		if p.Position < best.Position || (p.Position == best.Position && p.ID < best.ID) {
			best = p
		}
	}
	return best.ID
}

// resolveItemListScope picks which project owns listed items.
// settings.active stays `active`; override>0 must exist or ErrProject.
func resolveItemListScope(active, override int64, projects []Project) (int64, error) {
	if override <= 0 {
		return active, nil
	}
	if !projectIDExists(projects, override) {
		return 0, ErrProject
	}
	return override, nil
}

func projectIDExists(projects []Project, id int64) bool {
	for _, p := range projects {
		if p.ID == id {
			return true
		}
	}
	return false
}

// resolveCreateProjectID picks ItemInput.ProjectID when set, otherwise the resolved active.
func resolveCreateProjectID(in ItemInput, settings BoardSettings, projects []Project) (int64, error) {
	if in.ProjectID != nil {
		id := *in.ProjectID
		if id <= 0 || !projectIDExists(projects, id) {
			return 0, ErrProject
		}
		return id, nil
	}
	id := resolveActiveProjectID(settings.ActiveProjectID, projects)
	if id <= 0 {
		return 0, ErrProject
	}
	return id, nil
}

// repositionItemForProjectChange sets position and backlogPosition (and free offsetY) at the destination end.
func repositionItemForProjectChange(ctx context.Context, tx *sql.Tx, c *Item) error {
	nextPos, err := nextCardPosition(ctx, tx, c.ColumnID, c.ProjectID)
	if err != nil {
		return err
	}
	nextBacklog, err := nextBacklogPosition(ctx, tx, c.ProjectID)
	if err != nil {
		return err
	}
	c.Position = nextPos
	c.BacklogPosition = nextBacklog
	offsetY, free, err := placedOffsetY(ctx, tx, c.ColumnID, c.ProjectID)
	if err != nil {
		return err
	}
	if free {
		c.OffsetY = offsetY
	}
	return nil
}

func normalizeProjectName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 {
		return "", ErrProject
	}
	return name, nil
}

type settingsQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const projectSelectCols = `id, name, position, roadmap_view, roadmap_edit, repository_url, platforms, created_at, updated_at, created_by_user_id`
const projectPatchSelectCols = `id, name, position, roadmap_view, roadmap_edit, draw_my_map_embed_url, repository_url, created_at, updated_at`

func scanProjectRow(scan func(dest ...any) error) (Project, error) {
	var p Project
	var view, edit, platforms string
	var repo sql.NullString
	var creator sql.NullInt64
	if err := scan(&p.ID, &p.Name, &p.Position, &view, &edit, &repo, &platforms, &p.CreatedAt, &p.UpdatedAt, &creator); err != nil {
		return Project{}, err
	}
	p.CreatedByUserID = nullInt64Ptr(creator)
	p.RoadmapView = roadmapViewDefault(view)
	p.RoadmapEdit = roadmapEditDefault(edit)
	p.RepositoryURL = nullStringPtr(repo)
	p.Platforms = []string{}
	if platforms != "" {
		p.Platforms = strings.Split(platforms, ",")
	}
	return p, nil
}

// scanProjectPatchRow loads columns needed for UPDATE. Like draw_my_map_embed_url,
// repository_url is returned only as sql.NullString for the SET clause (not mirrored
// onto Project — loadProject after UPDATE is the source of truth for the response).
func scanProjectPatchRow(scan func(dest ...any) error) (Project, sql.NullString, sql.NullString, error) {
	var p Project
	var view, edit string
	var embed, repo sql.NullString
	if err := scan(&p.ID, &p.Name, &p.Position, &view, &edit, &embed, &repo, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return Project{}, sql.NullString{}, sql.NullString{}, err
	}
	p.RoadmapView = roadmapViewDefault(view)
	p.RoadmapEdit = roadmapEditDefault(edit)
	return p, embed, repo, nil
}

// listProjects returns the projects the caller of ctx may use.
func listProjects(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]Project, error) {
	projects, err := listAllProjects(ctx, q)
	if err != nil {
		return nil, err
	}
	return projectAccessFrom(ctx).filter(projects), nil
}

// listAllProjects ignores who is asking. Callers must not return the result to the caller of ctx.
func listAllProjects(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]Project, error) {
	return queryProjects(ctx, q, `SELECT `+projectSelectCols+` FROM projects ORDER BY position, id`)
}

func queryProjects(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, sqlQuery string) ([]Project, error) {
	rows, err := q.QueryContext(ctx, sqlQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := []Project{}
	for rows.Next() {
		p, err := scanProjectRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return projects, nil
}

func resolvedActiveProjectID(ctx context.Context, q settingsQuery) (int64, error) {
	projects, err := listProjects(ctx, q)
	if err != nil {
		return 0, err
	}
	settings, err := loadUserBoardSettings(ctx, q)
	if err != nil {
		return 0, err
	}
	return resolveActiveProjectID(settings.ActiveProjectID, projects), nil
}

func (r MySQLRepository) ListProjects(ctx context.Context) ([]Project, error) {
	return listProjects(ctx, r.DB)
}

func (r MySQLRepository) GetProject(ctx context.Context, id int64) (Project, error) {
	return loadProject(ctx, r.DB, id)
}

func (r MySQLRepository) GetProjectDrawMyMapEmbedURL(ctx context.Context, id int64) (*string, error) {
	if !projectAccessFrom(ctx).allows(id) {
		return nil, ErrNotFound
	}
	var raw sql.NullString
	err := r.DB.QueryRowContext(ctx, `SELECT draw_my_map_embed_url FROM projects WHERE id=?`, id).Scan(&raw)
	if err != nil {
		return nil, dbError(err)
	}
	return nullStringPtr(raw), nil
}

func (r MySQLRepository) PatchProject(ctx context.Context, id int64, patch ProjectPatch) (Project, error) {
	if !projectAccessFrom(ctx).allows(id) {
		return Project{}, ErrNotFound
	}
	if patch.Empty() {
		return Project{}, ErrProject
	}
	var platforms sql.NullString
	if patch.Platforms != nil {
		names, ok := normalizeProjectPlatforms(patch.Platforms)
		if !ok {
			return Project{}, ErrProjectPlatforms
		}
		platforms = sql.NullString{String: strings.Join(names, ","), Valid: true}
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer tx.Rollback()
	row := tx.QueryRowContext(ctx, `SELECT `+projectPatchSelectCols+` FROM projects WHERE id=? FOR UPDATE`, id)
	cur, embed, repo, err := scanProjectPatchRow(row.Scan)
	if err != nil {
		return Project{}, dbError(err)
	}
	name := cur.Name
	if patch.Name != nil {
		name, err = normalizeProjectName(*patch.Name)
		if err != nil {
			return Project{}, err
		}
	}
	view := cur.RoadmapView
	if patch.RoadmapView != nil {
		v, ok := NormalizeRoadmapView(*patch.RoadmapView)
		if !ok {
			return Project{}, ErrProject
		}
		view = v
	}
	edit := cur.RoadmapEdit
	if patch.RoadmapEdit != nil {
		e, ok := NormalizeRoadmapEdit(*patch.RoadmapEdit)
		if !ok {
			return Project{}, ErrProject
		}
		edit = e
	}
	if patch.DrawMyMapEmbedURL != nil {
		s := strings.TrimSpace(*patch.DrawMyMapEmbedURL)
		if s == "" {
			embed = sql.NullString{}
		} else {
			embed = sql.NullString{String: s, Valid: true}
		}
	}
	if patch.RepositoryURL != nil {
		s := strings.TrimSpace(*patch.RepositoryURL)
		if s == "" {
			repo = sql.NullString{}
		} else {
			repo = sql.NullString{String: s, Valid: true}
		}
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE projects SET name=?, roadmap_view=?, roadmap_edit=?, draw_my_map_embed_url=?, repository_url=?, platforms=COALESCE(?, platforms) WHERE id=?`,
		name, view, edit, embed, repo, platforms, id); err != nil {
		return Project{}, err
	}
	p, err := loadProject(ctx, tx, id)
	if err != nil {
		return Project{}, err
	}
	if err = tx.Commit(); err != nil {
		return Project{}, err
	}
	return p, nil
}

// ProjectExists reports whether the caller of ctx may use a project with this id (single SELECT 1).
func (r MySQLRepository) ProjectExists(ctx context.Context, id int64) (bool, error) {
	if !projectAccessFrom(ctx).allows(id) {
		return false, nil
	}
	var one int
	err := r.DB.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE id=? LIMIT 1`, id).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// CreateProject records the logged in user of ctx as the creator and first member, in the same
// transaction as the project. Without a user (jobs, tools) the project has neither.
func (r MySQLRepository) CreateProject(ctx context.Context, name string) (Project, error) {
	name, err := normalizeProjectName(name)
	if err != nil {
		return Project{}, err
	}
	creator, hasCreator := CurrentUser(ctx)
	if hasCreator {
		// Also before the lock: over the limit, nobody may make the others wait for it.
		var created int
		if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE created_by_user_id = ?`, creator.ID).Scan(&created); err != nil {
			return Project{}, err
		}
		if err := checkProjectLimit(creator, created); err != nil {
			return Project{}, err
		}
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, err
	}
	defer tx.Rollback()
	// Columns before projects, as every writer that needs both.
	if _, err := lockColumnRows(ctx, tx); err != nil {
		return Project{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT position, created_by_user_id FROM projects ORDER BY id FOR UPDATE`)
	if err != nil {
		return Project{}, err
	}
	maxPos, created := -1, 0
	for rows.Next() {
		var pos int
		var by sql.NullInt64
		if err = rows.Scan(&pos, &by); err != nil {
			rows.Close()
			return Project{}, err
		}
		if pos > maxPos {
			maxPos = pos
		}
		if by.Valid && by.Int64 == creator.ID {
			created++
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return Project{}, err
	}
	rows.Close()
	var creatorID *int64
	if hasCreator {
		if err := checkProjectLimit(creator, created); err != nil {
			return Project{}, err
		}
		creatorID = &creator.ID
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO projects(name, position, created_by_user_id) VALUES(?, ?, ?)`, name, maxPos+1, creatorID)
	if err != nil {
		return Project{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Project{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT IGNORE INTO item_number_sequence(project_id, next_number) VALUES(?, 1)`, id); err != nil {
		return Project{}, err
	}
	if creatorID != nil {
		if _, err = tx.ExecContext(ctx, `INSERT INTO project_members(project_id, user_id) VALUES(?, ?)`, id, *creatorID); err != nil {
			return Project{}, err
		}
	}
	if err = insertDefaultColumns(ctx, tx, id); err != nil {
		return Project{}, err
	}
	// The access of ctx was read before this project existed.
	p, err := loadAnyProject(ctx, tx, id)
	if err != nil {
		return Project{}, err
	}
	if err = tx.Commit(); err != nil {
		return Project{}, err
	}
	return p, nil
}

func (r MySQLRepository) UpdateProject(ctx context.Context, id int64, name string) (Project, error) {
	return r.PatchProject(ctx, id, ProjectPatch{Name: &name})
}

func (r MySQLRepository) DeleteProject(ctx context.Context, id int64) error {
	if !projectAccessFrom(ctx).allows(id) {
		return ErrNotFound
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = lockColumnRows(ctx, tx); err != nil {
		return err
	}
	if err = assertProjectDeletable(ctx, tx, id); err != nil {
		return err
	}
	if err = deleteProjectRowsTx(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// deleteProjectRowsTx deletes a project without items and what belongs to it. The caller holds the
// columns (lockColumnRows).
func deleteProjectRowsTx(ctx context.Context, tx *sql.Tx, id int64) error {
	if err := deleteRoadmapForProjectTx(ctx, tx, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM item_templates WHERE project_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sprints WHERE project_id=?`, id); err != nil {
		return err
	}
	// Sequence FK blocks project DELETE; remove the per-project counter first.
	if _, err := tx.ExecContext(ctx, `DELETE FROM item_number_sequence WHERE project_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id=?`, id); err != nil {
		return dbError(err)
	}
	return nil
}

// assertProjectDeletable locks project rows and returns ErrNotFound / ErrProjectConflict.
func assertProjectDeletable(ctx context.Context, tx *sql.Tx, id int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM projects ORDER BY id FOR UPDATE`)
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var pid int64
		if err = rows.Scan(&pid); err != nil {
			rows.Close()
			return err
		}
		if pid == id {
			found = true
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if !found {
		return ErrNotFound
	}
	var items int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE project_id=?`, id).Scan(&items); err != nil {
		return err
	}
	// The projects of trials do not count: an admin would be left with none in sight.
	var others int
	if err = tx.QueryRowContext(ctx, `
SELECT COUNT(*) FROM projects p
 WHERE p.id <> ? AND NOT `+trialUserSQL("p.created_by_user_id"), id).Scan(&others); err != nil {
		return err
	}
	if items > 0 || others == 0 {
		return ErrProjectConflict
	}
	return nil
}

func loadProject(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (Project, error) {
	if !projectAccessFrom(ctx).allows(id) {
		return Project{}, ErrNotFound
	}
	return loadAnyProject(ctx, q, id)
}

// loadAnyProject ignores who is asking.
func loadAnyProject(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (Project, error) {
	row := q.QueryRowContext(ctx, `SELECT `+projectSelectCols+` FROM projects WHERE id=?`, id)
	p, err := scanProjectRow(row.Scan)
	if err != nil {
		return Project{}, dbError(err)
	}
	return p, nil
}
