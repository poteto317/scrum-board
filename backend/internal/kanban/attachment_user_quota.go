package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// maxAttachmentBytesPerUser is what one person may have stored in all projects together: files of items and
// comments, and images and videos of the AI chat. It has the exceptions of the limits of a project.
const maxAttachmentBytesPerUser int64 = 100 << 20

// userAttachmentLockWaitSeconds is how long an upload waits for the other uploads of the user.
const userAttachmentLockWaitSeconds = 5

var (
	ErrAttachmentUserQuota = errors.New("attachment user quota")
	// errUserAttachmentsBusy: the other uploads of the user did not end in time.
	errUserAttachmentsBusy = errors.New("attachment uploads of the user busy")
)

const msgAttachmentUserQuota = "保存できる添付は、1人あたり合計100MiBまでです（アーカイブとゴミ箱のアイテムの分と、「AIに聞く」の分を含みます）。要らない添付や会話を削除してください。送っていない画像と動画は、1日たつと消えます。"

// fitsUserAttachments answers whether someone who has used bytes may store add more.
func fitsUserAttachments(used, add int64) error {
	if used+add > maxAttachmentBytesPerUser {
		return ErrAttachmentUserQuota
	}
	return nil
}

func userAttachmentLockName(userID int64) string {
	return fmt.Sprintf("scrum:attachments:%d", userID)
}

// withUserAttachmentsTx runs fn in a transaction while no other upload of the user adds a row. A lock of
// the row of the user would deadlock with the writers whose foreign keys share it.
func withUserAttachmentsTx(ctx context.Context, db *sql.DB, userID int64, fn func(*sql.Tx) error) error {
	err := withNamedLockTx(ctx, db, userAttachmentLockName(userID), userAttachmentLockWaitSeconds, fn)
	if errors.Is(err, errNamedLockBusy) {
		return errUserAttachmentsBusy
	}
	return err
}

// checkUserAttachmentRoom returns ErrAttachmentUserQuota when the user may not store add more bytes in the
// project. The caller runs in withUserAttachmentsTx, after fillChatImageSizesOfUser.
func checkUserAttachmentRoom(ctx context.Context, tx *sql.Tx, projectID, userID, add int64) error {
	limited, err := limitsApply(ctx, tx, projectID)
	if err != nil || !limited {
		return err
	}
	// Only in projects the user is a member of: elsewhere nothing can be deleted any more.
	const counted = ` IN (SELECT m.project_id FROM project_members m JOIN projects p ON p.id = m.project_id
                WHERE m.user_id = ? AND ` + limitedProjectSQL + `)`
	var used int64
	err = tx.QueryRowContext(ctx, `
SELECT (SELECT COALESCE(SUM(a.byte_size), 0) FROM item_attachments a JOIN items i ON i.id = a.item_id
         WHERE a.created_by_user_id = ? AND i.project_id`+counted+`)
     + (SELECT COALESCE(SUM(c.byte_size), 0) FROM project_ai_chat_images c
         WHERE c.user_id = ? AND c.project_id`+counted+`)`, userID, userID, userID, userID).Scan(&used)
	if err != nil {
		return err
	}
	return fitsUserAttachments(used, add)
}

type chatImagesToCopyKey struct{}

// withChatImagesToCopy is ctx for one of several copies of chat images to an item: the images with these ids
// come after it, so making room for it must not delete them.
func withChatImagesToCopy(ctx context.Context, ids []int64) context.Context {
	return context.WithValue(ctx, chatImagesToCopyKey{}, ids)
}

func chatImagesToCopy(ctx context.Context) []int64 {
	ids, _ := ctx.Value(chatImagesToCopyKey{}).([]int64)
	return ids
}

// makeUserAttachmentRoom is checkUserAttachmentRoom for a file of an item. It deletes the expired unsent chat
// images only when there is no room: they may still be in the input of the chat.
func makeUserAttachmentRoom(ctx context.Context, tx *sql.Tx, projectID, userID, add int64) error {
	if err := fillChatImageSizesOfUser(ctx, tx, userID); err != nil {
		return err
	}
	err := checkUserAttachmentRoom(ctx, tx, projectID, userID, add)
	if !errors.Is(err, ErrAttachmentUserQuota) {
		return err
	}
	if err := deleteExpiredPendingImagesOfUser(ctx, tx, userID, expiredPendingCutoff(time.Now()), chatImagesToCopy(ctx)); err != nil {
		return err
	}
	return checkUserAttachmentRoom(ctx, tx, projectID, userID, add)
}
