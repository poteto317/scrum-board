package kanban

import (
	"context"
	"encoding/json"
)

// HiddenChatModels returns the user's exclusions across projects. NULL shows all models.
func (r MySQLRepository) HiddenChatModels(ctx context.Context, userID int64) ([]ChatModelID, error) {
	var data []byte
	if err := r.DB.QueryRowContext(ctx, "SELECT hidden_chat_models FROM users WHERE id=?", userID).Scan(&data); err != nil {
		return nil, err
	}
	if data == nil {
		return nil, nil
	}
	var models []ChatModelID
	if err := json.Unmarshal(data, &models); err != nil {
		return nil, err
	}
	return models, nil
}

func (r MySQLRepository) SetHiddenChatModels(ctx context.Context, userID int64, models []ChatModelID) error {
	var value any
	if len(models) > 0 {
		data, err := json.Marshal(models)
		if err != nil {
			return err
		}
		value = string(data)
	}
	_, err := r.DB.ExecContext(ctx, "UPDATE users SET hidden_chat_models=? WHERE id=?", value, userID)
	return err
}
