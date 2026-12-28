package kanban

import "context"

func (r MySQLRepository) lockAIKey(ctx context.Context, provider string) (func(), error) {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	release, err := acquireNamedLock(ctx, conn, "scrumboard_ai_key_"+provider, 0)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return func() { release(); conn.Close() }, nil
}
