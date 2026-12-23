package kanban

import (
	"context"
	"errors"
)

// migrateLockWaitSeconds は、マイグレーションが名前付きロックを待つ秒数の標準値。
const migrateLockWaitSeconds = 30

// acquireMigrateLock は名前付きロック name を最大 waitSeconds 秒待って取り、解放の関数を返す。
// 取れなければ busyMessage のエラーを返す（release は nil）。GET_LOCK のエラーは包まずに返す。
// 取得と解放は r.DB（接続プール）で発行するので、解放が取得と別の接続になることがある。
// release は ctx をそのまま使い、解放のエラーは捨てる。
func (r MySQLRepository) acquireMigrateLock(ctx context.Context, name string, waitSeconds int, busyMessage string) (release func(), err error) {
	var locked int
	if err := r.DB.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", name, waitSeconds).Scan(&locked); err != nil {
		return nil, err
	}
	if locked != 1 {
		return nil, errors.New(busyMessage)
	}
	return func() {
		_, _ = r.DB.ExecContext(ctx, "SELECT RELEASE_LOCK(?)", name)
	}, nil
}
