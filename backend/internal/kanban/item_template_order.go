package kanban

import (
	"context"
	"database/sql"
)

func (r MySQLRepository) ReorderItemTemplates(ctx context.Context, projectID int64, ids []int64) ([]ItemTemplate, error) {
	if err := validateItemTemplateOrder(ids); err != nil {
		return nil, err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = ensureProjectExistsTx(ctx, tx, projectID); err != nil {
		return nil, err
	}
	existing, err := lockAndListItemTemplates(ctx, tx, projectID)
	if err != nil {
		return nil, err
	}
	if !sameItemTemplateIDSet(existing, ids) {
		return nil, ErrItemTemplateMismatch
	}
	for pos, id := range ids {
		if _, err = tx.ExecContext(ctx, "UPDATE item_templates SET position=? WHERE id=? AND project_id=?", pos, id, projectID); err != nil {
			return nil, err
		}
	}
	list, err := listItemTemplatesTx(ctx, tx, projectID)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return list, nil
}

func lockAndListItemTemplates(ctx context.Context, tx *sql.Tx, projectID int64) ([]ItemTemplate, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, project_id, name, title_template, description_template, position
FROM item_templates WHERE project_id=? ORDER BY id FOR UPDATE`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ItemTemplate{}
	for rows.Next() {
		var item ItemTemplate
		if err = rows.Scan(&item.ID, &item.ProjectID, &item.Name, &item.TitleTemplate, &item.DescriptionTemplate, &item.Position); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func listItemTemplatesTx(ctx context.Context, tx *sql.Tx, projectID int64) ([]ItemTemplate, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, project_id, name, title_template, description_template, position
FROM item_templates WHERE project_id=? ORDER BY position ASC, id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ItemTemplate{}
	for rows.Next() {
		var item ItemTemplate
		if err = rows.Scan(&item.ID, &item.ProjectID, &item.Name, &item.TitleTemplate, &item.DescriptionTemplate, &item.Position); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func sameItemTemplateIDSet(existing []ItemTemplate, requested []int64) bool {
	if len(existing) != len(requested) {
		return false
	}
	known := make(map[int64]struct{}, len(existing))
	for _, item := range existing {
		known[item.ID] = struct{}{}
	}
	for _, id := range requested {
		if _, ok := known[id]; !ok {
			return false
		}
	}
	return true
}
