package kanban

import (
	"context"
	"fmt"
)

// マイグレーションが使う、スキーマの存在確認と「無ければ足す」の共通処理。
// r.DB（接続プール）で実行する。名前付きロックと同じ接続で確かめる必要があるマイグレーション
// （*sql.Conn を使うもの）は、これを使わない。ほかのインスタンスを待たせるロックを別の接続で
// 持っているだけなら、使ってよい（InitializeProjectMembers）。

func (r MySQLRepository) tableExists(ctx context.Context, name string) (bool, error) {
	var n int
	err := r.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`,
		name,
	).Scan(&n)
	return n > 0, err
}

func (r MySQLRepository) columnExists(ctx context.Context, table, column string) (bool, error) {
	var n int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, table, column).Scan(&n)
	return n > 0, err
}

func (r MySQLRepository) indexExists(ctx context.Context, table, index string) (bool, error) {
	var n int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?`, table, index).Scan(&n)
	return n > 0, err
}

func (r MySQLRepository) foreignKeyExists(ctx context.Context, table, name string) (bool, error) {
	var n int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.TABLE_CONSTRAINTS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND CONSTRAINT_NAME = ? AND CONSTRAINT_TYPE = 'FOREIGN KEY'`,
		table, name,
	).Scan(&n)
	return n > 0, err
}

// addColumnIfMissing は table.column が無いときだけ ddl（完全な ALTER TABLE 文）を実行する。
// 実行したとき added は true。足したときだけ続きの処理をする呼び出し側が使う。
func (r MySQLRepository) addColumnIfMissing(ctx context.Context, table, column, ddl string) (added bool, err error) {
	exists, err := r.columnExists(ctx, table, column)
	if err != nil {
		return false, fmt.Errorf("check %s.%s: %w", table, column, err)
	}
	if exists {
		return false, nil
	}
	if _, err = r.DB.ExecContext(ctx, ddl); err != nil {
		return false, fmt.Errorf("add %s.%s: %w", table, column, err)
	}
	return true, nil
}

// addIndexIfMissing は table に index が無いときだけ ddl（完全な ALTER TABLE 文）を実行する。
func (r MySQLRepository) addIndexIfMissing(ctx context.Context, table, index, ddl string) error {
	exists, err := r.indexExists(ctx, table, index)
	if err != nil {
		return fmt.Errorf("check %s: %w", index, err)
	}
	if exists {
		return nil
	}
	if _, err = r.DB.ExecContext(ctx, ddl); err != nil {
		return fmt.Errorf("add %s: %w", index, err)
	}
	return nil
}
