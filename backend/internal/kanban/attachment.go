package kanban

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	attachmentMaxBytes      = 5 << 20  // 5 MiB: images and PDFs
	attachmentVideoMaxBytes = 25 << 20 // 25 MiB: videos (kept whole, never shrunk)
	attachmentMaxCount      = 20
	attachmentMaxName       = 200
	attachmentMaxConcurrent = 4
)

// defaultMaxProjectAttachmentBytes is the total stored bytes allowed per project.
const defaultMaxProjectAttachmentBytes int64 = 100 << 20 // 100 MiB

// maxProjectBytes is the per-project attachment quota: the default unless a test lowered it.
func (r MySQLRepository) maxProjectBytes() int64 {
	return quotaOrDefault(r.maxProjectAttachmentBytes)
}

// quotaOrDefault maps the unset (<= 0) quota to the default.
func quotaOrDefault(configured int64) int64 {
	if configured > 0 {
		return configured
	}
	return defaultMaxProjectAttachmentBytes
}

var (
	ErrAttachmentLimit   = errors.New("attachment limit")
	ErrAttachmentInvalid = errors.New("attachment invalid")
	ErrAttachmentQuota   = errors.New("attachment project quota")

	// The size errors are ErrAttachmentInvalid too (errors.Is); failAttachment words each by kind.
	errAttachmentImageTooLarge = fmt.Errorf("%w: image or pdf over %d bytes", ErrAttachmentInvalid, attachmentMaxBytes)
	errAttachmentVideoTooLarge = fmt.Errorf("%w: video over %d bytes", ErrAttachmentInvalid, attachmentVideoMaxBytes)
)

// Attachment is the JSON meta for an uploaded attachment (image or PDF).
type Attachment struct {
	ID           int64     `json:"id"`
	ItemID       int64     `json:"itemId"`
	CommentID    *int64    `json:"commentId,omitempty"`
	Field        string    `json:"field"`
	ContentType  string    `json:"contentType"`
	ByteSize     int64     `json:"byteSize"`
	OriginalName string    `json:"originalName"`
	CreatedAt    time.Time `json:"createdAt"`
}

// imageAttachmentMIME is the set used for inline display and Content-Disposition omission.
var imageAttachmentMIME = map[string]struct{}{
	"image/jpeg": {},
	"image/png":  {},
	"image/gif":  {},
	"image/webp": {},
}

// videoAttachmentMIME is the video types (also shown inline, without Content-Disposition).
var videoAttachmentMIME = map[string]struct{}{
	"video/mp4":       {},
	"video/webm":      {},
	"video/quicktime": {},
}

// allowedAttachmentMIME is every type the upload API accepts (images + PDF + videos).
var allowedAttachmentMIME = func() map[string]struct{} {
	m := make(map[string]struct{}, len(imageAttachmentMIME)+len(videoAttachmentMIME)+1)
	for k, v := range imageAttachmentMIME {
		m[k] = v
	}
	for k, v := range videoAttachmentMIME {
		m[k] = v
	}
	m["application/pdf"] = struct{}{}
	return m
}()

func isImageAttachmentMIME(contentType string) bool {
	_, ok := imageAttachmentMIME[strings.TrimSpace(strings.ToLower(contentType))]
	return ok
}

func isVideoAttachmentMIME(contentType string) bool {
	_, ok := videoAttachmentMIME[strings.TrimSpace(strings.ToLower(contentType))]
	return ok
}

// attachmentMaxBytesFor is the size limit of one attachment of this type: 25 MiB for a video,
// 5 MiB for everything else.
func attachmentMaxBytesFor(contentType string) int64 {
	if isVideoAttachmentMIME(contentType) {
		return attachmentVideoMaxBytes
	}
	return attachmentMaxBytes
}

// scrubAttachmentDisplayName removes characters that break markdown labels or HTTP headers.
func scrubAttachmentDisplayName(name string) string {
	name = strings.ReplaceAll(name, "]", "")
	name = strings.ReplaceAll(name, "\n", "")
	name = strings.ReplaceAll(name, "\r", "")
	return strings.TrimSpace(name)
}

func sanitizeAttachmentName(name, fallback string) string {
	name = scrubAttachmentDisplayName(name)
	if name == "" {
		if fallback == "" {
			fallback = "file"
		}
		return fallback
	}
	if utf8.RuneCountInString(name) > attachmentMaxName {
		runes := []rune(name)
		name = string(runes[:attachmentMaxName])
	}
	return name
}

func sanitizeAttachmentAlt(name string) string {
	return sanitizeAttachmentName(name, "image")
}

func attachmentObjectKey(itemID, attachmentID int64) string {
	return fmt.Sprintf("items/%d/attachments/%d", itemID, attachmentID)
}

func pendingObjectKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return "pending/" + hex.EncodeToString(b[:])
}

// stripAttachmentMarkup removes the markup that points at this attachment: ![alt](path),
// [label](path) and the same with a title after the path (![alt](path "video"), "sm", …).
func stripAttachmentMarkup(text string, itemNumber, attachmentID int64) string {
	path := AttachmentContentPath(itemNumber, attachmentID)
	// Replace only markups that reference this attachment id (path is unique per id).
	needle := "](" + path
	var b strings.Builder
	rest := text
	for {
		idx := strings.Index(rest, needle)
		if idx < 0 {
			b.WriteString(rest)
			break
		}
		tail := idx + len(needle)
		end := attachmentMarkupEnd(rest[tail:])
		if end < 0 {
			b.WriteString(rest[:tail])
			rest = rest[tail:]
			continue
		}
		// Walk back to '[' of ![alt](path) or [label](path); skip if a newline sits in the label.
		bracket := strings.LastIndex(rest[:idx], "[")
		if bracket < 0 || strings.Contains(rest[bracket:idx], "\n") {
			b.WriteString(rest[:tail+end])
			rest = rest[tail+end:]
			continue
		}
		start := bracket
		if bracket > 0 && rest[bracket-1] == '!' {
			start = bracket - 1
		}
		b.WriteString(rest[:start])
		rest = rest[tail+end:]
	}
	return b.String()
}

// attachmentMarkupEnd is the length of what closes a markup after its path, up to and including
// the first ")". The text before that ")" must be, as in the frontend's
// splitMarkdownLinkDestination (/^(\S+)(?:\s+"([^"]*)")?\s*$/ on what sits between the parentheses),
// an optional title after one or more whitespace characters (a tab or a newline too) and then
// optional whitespace. It is -1 when it is not.
func attachmentMarkupEnd(after string) int {
	end := strings.IndexByte(after, ')')
	if end < 0 {
		return -1
	}
	rest := after[:end]
	if trimmed := strings.TrimLeftFunc(rest, isJSSpace); len(trimmed) < len(rest) && strings.HasPrefix(trimmed, `"`) {
		closing := strings.IndexByte(trimmed[1:], '"')
		if closing < 0 {
			return -1
		}
		rest = trimmed[1+closing+1:]
	}
	if strings.TrimFunc(rest, isJSSpace) != "" {
		return -1
	}
	return end + 1
}

// isJSSpace is the set of characters `\s` matches in a JavaScript regular expression.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return r >= '\u2000' && r <= '\u200a'
}

func detectAttachmentMIME(header []byte) string {
	if len(header) >= 4 && bytes.Equal(header[:4], []byte("%PDF")) {
		return "application/pdf"
	}
	if len(header) >= 3 && header[0] == 0xff && header[1] == 0xd8 && header[2] == 0xff {
		return "image/jpeg"
	}
	if len(header) >= 8 && bytes.Equal(header[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "image/png"
	}
	if len(header) >= 6 && (bytes.Equal(header[:6], []byte("GIF87a")) || bytes.Equal(header[:6], []byte("GIF89a"))) {
		return "image/gif"
	}
	if len(header) >= 12 && bytes.Equal(header[:4], []byte("RIFF")) && bytes.Equal(header[8:12], []byte("WEBP")) {
		return "image/webp"
	}
	if len(header) >= 12 && bytes.Equal(header[4:8], []byte("ftyp")) {
		return detectFtypMIME(header[8:12])
	}
	// WebM: the EBML magic, then a DocType of "webm" within the next 64 bytes (Matroska has "matroska").
	if len(header) >= 4 && bytes.Equal(header[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}) {
		window := header[4:]
		if len(window) > 64 {
			window = window[:64]
		}
		if bytes.Contains(window, []byte("webm")) {
			return "video/webm"
		}
	}
	return ""
}

// notVideoFtypBrands are ISO-BMFF brands of files that are not videos (images, audio). A deny
// list on purpose: valid video brands (isom, mp41, mp42, avc1, M4V , dash, …) are too many.
var notVideoFtypBrands = map[string]struct{}{
	"heic": {}, "heix": {}, "hevc": {}, "hevx": {}, "heim": {}, "heis": {},
	"mif1": {}, "mif2": {}, "msf1": {}, "avif": {}, "avis": {}, "avci": {}, "avcs": {},
	"hevm": {}, "hevs": {}, "jp2 ": {}, "jpx ": {}, "jpm ": {},
	"M4A ": {}, "M4B ": {}, "M4P ": {}, "f4a ": {}, "crx ": {},
}

// detectFtypMIME classifies a file whose bytes 4–8 are "ftyp" by its major brand (bytes 8–12):
// "qt  " is MOV (checked first), a non-video brand is rejected, anything else is MP4.
func detectFtypMIME(brand []byte) string {
	if string(brand) == "qt  " {
		return "video/quicktime"
	}
	if _, no := notVideoFtypBrands[string(brand)]; no {
		return ""
	}
	return "video/mp4"
}

func validateAttachmentMIME(declared string, magic []byte) error {
	declared = strings.TrimSpace(strings.ToLower(declared))
	if _, ok := allowedAttachmentMIME[declared]; !ok {
		return ErrAttachmentInvalid
	}
	got := detectAttachmentMIME(magic)
	if got == "" || got != declared {
		return ErrAttachmentInvalid
	}
	return nil
}

func normalizeAttachmentField(field string) (string, error) {
	switch field {
	case "description", "solution", "comment":
		return field, nil
	default:
		return "", ErrAttachmentInvalid
	}
}

// readUpToLimit reads at most limit bytes of body; it reads one byte more to tell whether the
// body is longer than the limit (tooLarge), and never holds more than limit+1 bytes.
func readUpToLimit(body io.Reader, limit int64) (data []byte, tooLarge bool, err error) {
	data, err = io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, false, err
	}
	return data, int64(len(data)) > limit, nil
}

// isChatAttachableMIME reports whether an AI chat message may carry this type: images and videos
// only (a PDF cannot go to the model).
func isChatAttachableMIME(contentType string) bool {
	return isImageAttachmentMIME(contentType) || isVideoAttachmentMIME(contentType)
}

// readAttachmentUpload reads an upload of the declared (normalized) type and checks it: the type
// must be allowed, the bytes must be of that type, and they must fit the limit of that kind. The
// client-declared size is ignored. The declared type already tells the kind, so at most that
// kind's limit + 1 byte (5 MiB, or 25 MiB for a video) is read, never more.
func readAttachmentUpload(contentType string, body io.Reader) ([]byte, error) {
	if _, ok := allowedAttachmentMIME[contentType]; !ok {
		return nil, ErrAttachmentInvalid
	}
	data, tooLarge, err := readUpToLimit(body, attachmentMaxBytesFor(contentType))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, ErrAttachmentInvalid
	}
	if tooLarge {
		if isVideoAttachmentMIME(contentType) {
			return nil, errAttachmentVideoTooLarge
		}
		return nil, errAttachmentImageTooLarge
	}
	if err := validateAttachmentMIME(contentType, data); err != nil {
		return nil, err
	}
	return data, nil
}

// attachmentNameFallback is the name used when the upload has none.
func attachmentNameFallback(contentType string) string {
	switch {
	case isImageAttachmentMIME(contentType):
		return "image"
	case isVideoAttachmentMIME(contentType):
		return "video"
	}
	return "file"
}

// CreateAttachment inserts a row, puts the blob, and compensates on Put failure.
// userID must be the user of ctx: the role comes from ctx, the usage from userID. nil is for work without
// an owner, for which the limit of a person does not hold.
func (r MySQLRepository) CreateAttachment(
	ctx context.Context,
	blobs BlobStorage,
	itemID int64,
	field string,
	commentID *int64,
	name, contentType string,
	size int64,
	body io.Reader,
	userID *int64,
) (Attachment, error) {
	if blobs == nil {
		return Attachment{}, ErrBlobStorageUnavailable
	}
	field, err := normalizeAttachmentField(field)
	if err != nil {
		return Attachment{}, err
	}
	contentType = strings.TrimSpace(strings.ToLower(contentType))
	data, err := readAttachmentUpload(contentType, body)
	if err != nil {
		return Attachment{}, err
	}
	size = int64(len(data))
	name = sanitizeAttachmentName(name, attachmentNameFallback(contentType))

	row := newAttachmentRow{
		itemID: itemID, commentID: commentID, field: field, contentType: contentType, size: size, name: name, userID: userID,
	}
	var id int64
	insert := func(tx *sql.Tx) (err error) {
		id, err = r.insertAttachment(ctx, tx, row)
		return err
	}
	if userID != nil {
		err = withUserAttachmentsTx(ctx, r.DB, *userID, insert)
	} else {
		err = withTx(ctx, r.DB, insert)
	}
	if err != nil {
		return Attachment{}, err
	}
	finalKey := attachmentObjectKey(itemID, id)

	if err = blobs.Put(ctx, finalKey, bytes.NewReader(data), size, contentType); err != nil {
		// Also when ctx was cancelled, which is one reason for Put to fail.
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, derr := r.DB.ExecContext(cleanupCtx, `DELETE FROM item_attachments WHERE id=?`, id); derr != nil {
			slog.Error("delete attachment row after failed put", "id", id, "error", derr)
		}
		if errors.Is(err, ErrBlobStorageUnavailable) {
			return Attachment{}, err
		}
		return Attachment{}, fmt.Errorf("put blob: %w", err)
	}

	return r.getAttachment(ctx, itemID, id)
}

type newAttachmentRow struct {
	itemID      int64
	commentID   *int64
	field       string
	contentType string
	size        int64
	name        string
	userID      *int64
}

// insertAttachment checks the limits and adds the row. With a user, tx is of withUserAttachmentsTx.
func (r MySQLRepository) insertAttachment(ctx context.Context, tx *sql.Tx, row newAttachmentRow) (int64, error) {
	// Serialize attachment inserts per item (count check vs concurrent POSTs).
	var lockedItem, projectID int64
	if err := tx.QueryRowContext(ctx, `SELECT id, project_id FROM items
WHERE id=? AND deleted_at IS NULL AND archived_at IS NULL FOR UPDATE`, row.itemID).Scan(&lockedItem, &projectID); err != nil {
		return 0, dbError(err)
	}
	if pid := scopedProjectID(ctx); pid != 0 && pid != projectID {
		return 0, ErrNotFound
	}
	var projectBytes int64
	if err := tx.QueryRowContext(ctx, `
SELECT COALESCE(SUM(a.byte_size), 0)
  FROM item_attachments a
  INNER JOIN items i ON i.id = a.item_id
 WHERE i.project_id = ? AND i.deleted_at IS NULL`, projectID).Scan(&projectBytes); err != nil {
		return 0, err
	}
	if projectBytes+row.size > r.maxProjectBytes() {
		return 0, ErrAttachmentQuota
	}
	if row.userID != nil {
		// After the lock of the item: a read before it would make the counts of this function old.
		if err := makeUserAttachmentRoom(ctx, tx, projectID, *row.userID, row.size); err != nil {
			return 0, err
		}
	}
	if row.commentID != nil {
		var commentItem int64
		err := tx.QueryRowContext(ctx, `SELECT item_id FROM item_comments WHERE id=? FOR UPDATE`, *row.commentID).Scan(&commentItem)
		if err != nil {
			return 0, dbError(err)
		}
		if commentItem != row.itemID {
			return 0, ErrAttachmentInvalid
		}
	}

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_attachments WHERE item_id=?`, row.itemID).Scan(&count); err != nil {
		return 0, err
	}
	if count >= attachmentMaxCount {
		return 0, ErrAttachmentLimit
	}

	pending := pendingObjectKey()
	res, err := tx.ExecContext(ctx, `
INSERT INTO item_attachments(item_id, comment_id, field, object_key, content_type, byte_size, original_name, created_by_user_id)
VALUES (?,?,?,?,?,?,?,?)`,
		row.itemID, row.commentID, row.field, pending, row.contentType, row.size, row.name, row.userID)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	finalKey := attachmentObjectKey(row.itemID, id)
	if _, err = tx.ExecContext(ctx, `UPDATE item_attachments SET object_key=? WHERE id=?`, finalKey, id); err != nil {
		return 0, err
	}
	return id, nil
}

// GetAttachment is the attachment's row for the item (ErrNotFound when it is not that item's).
func (r MySQLRepository) GetAttachment(ctx context.Context, itemID, id int64) (Attachment, error) {
	return r.getAttachment(ctx, itemID, id)
}

func (r MySQLRepository) getAttachment(ctx context.Context, itemID, id int64) (Attachment, error) {
	var a Attachment
	var commentID sql.NullInt64
	var created time.Time
	err := r.DB.QueryRowContext(ctx, `
SELECT id, item_id, comment_id, field, content_type, byte_size, original_name, created_at
  FROM item_attachments WHERE id=? AND item_id=?`+childProjectPredicate, id, itemID, scopedProjectID(ctx), scopedProjectID(ctx)).
		Scan(&a.ID, &a.ItemID, &commentID, &a.Field, &a.ContentType, &a.ByteSize, &a.OriginalName, &created)
	if err != nil {
		return Attachment{}, dbError(err)
	}
	a.CommentID = nullInt64Ptr(commentID)
	a.CreatedAt = created.UTC()
	return a, nil
}

func (r MySQLRepository) ListAttachments(ctx context.Context, itemID int64) ([]Attachment, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT id, item_id, comment_id, field, content_type, byte_size, original_name, created_at
  FROM item_attachments WHERE item_id=?`+childProjectPredicate+` ORDER BY id`, itemID, scopedProjectID(ctx), scopedProjectID(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		var a Attachment
		var commentID sql.NullInt64
		var created time.Time
		if err = rows.Scan(&a.ID, &a.ItemID, &commentID, &a.Field, &a.ContentType, &a.ByteSize, &a.OriginalName, &created); err != nil {
			return nil, err
		}
		a.CommentID = nullInt64Ptr(commentID)
		a.CreatedAt = created.UTC()
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r MySQLRepository) attachmentObjectKey(ctx context.Context, itemID, id int64) (string, string, error) {
	var key, contentType string
	err := r.DB.QueryRowContext(ctx, `
SELECT object_key, content_type FROM item_attachments WHERE id=? AND item_id=?`+childProjectPredicate, id, itemID, scopedProjectID(ctx), scopedProjectID(ctx)).
		Scan(&key, &contentType)
	if err != nil {
		return "", "", dbError(err)
	}
	return key, contentType, nil
}

func (r MySQLRepository) OpenAttachmentContent(ctx context.Context, blobs BlobStorage, itemID, id int64) (io.ReadCloser, string, error) {
	if blobs == nil {
		return nil, "", ErrBlobStorageUnavailable
	}
	key, contentType, err := r.attachmentObjectKey(ctx, itemID, id)
	if err != nil {
		return nil, "", err
	}
	rc, ct, err := blobs.Get(ctx, key)
	if err != nil {
		return nil, "", err
	}
	// The type stored at upload (an allowlisted image type) is the source of truth.
	if contentType != "" {
		ct = contentType
	}
	return rc, ct, nil
}

func (r MySQLRepository) ListAttachmentObjectKeysByItemID(ctx context.Context, itemID int64) ([]string, error) {
	return r.listAttachmentKeys(ctx, `SELECT object_key FROM item_attachments WHERE item_id=?`, itemID)
}

func (r MySQLRepository) ListAttachmentObjectKeysByCommentID(ctx context.Context, commentID int64) ([]string, error) {
	return r.listAttachmentKeys(ctx, `SELECT object_key FROM item_attachments WHERE comment_id=?`, commentID)
}

func (r MySQLRepository) AttachmentObjectKeyExists(ctx context.Context, objectKey string) (bool, error) {
	var n int
	err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_attachments WHERE object_key=?`, objectKey).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r MySQLRepository) listAttachmentKeys(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

// ListAttachmentObjectKeysForExpiredTrash matches purgeExpired candidate items.
func (r MySQLRepository) ListAttachmentObjectKeysForExpiredTrash(ctx context.Context, projectID int64) ([]string, error) {
	cutoff := trashCutoff(time.Now().UTC())
	var rows *sql.Rows
	var err error
	if projectID > 0 {
		rows, err = r.DB.QueryContext(ctx, `
SELECT a.object_key FROM item_attachments a
 INNER JOIN items i ON i.id=a.item_id
 WHERE i.project_id=? AND i.deleted_at IS NOT NULL AND i.deleted_at<=?`, projectID, cutoff)
	} else {
		rows, err = r.DB.QueryContext(ctx, `
SELECT a.object_key FROM item_attachments a
 INNER JOIN items i ON i.id=a.item_id
 WHERE i.deleted_at IS NOT NULL AND i.deleted_at<=?`, cutoff)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

// DeleteAttachment strips markup, removes the DB row (one TX), then best-effort deletes the blob.
func (r MySQLRepository) DeleteAttachment(ctx context.Context, blobs BlobStorage, itemID, attachmentID, itemNumber int64) error {
	key, _, err := r.attachmentObjectKey(ctx, itemID, attachmentID)
	if err != nil {
		return err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = ensureActiveItemForWrite(ctx, tx, itemID); err != nil {
		return err
	}
	if err = r.stripAttachmentFromBodiesTx(ctx, tx, itemID, itemNumber, attachmentID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM item_attachments WHERE id=? AND item_id=?`, attachmentID, itemID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if blobs != nil {
		if delErr := blobs.Delete(ctx, key); delErr != nil {
			slog.Error("attachment blob delete after DB remove", "key", key, "error", delErr)
		}
	}
	return nil
}

type dbQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (r MySQLRepository) stripAttachmentFromBodiesTx(ctx context.Context, db dbQuerier, itemID, itemNumber, attachmentID int64) error {
	var description, solution string
	err := db.QueryRowContext(ctx, `SELECT description, COALESCE(solution,'') FROM items WHERE id=? FOR UPDATE`, itemID).
		Scan(&description, &solution)
	if err != nil {
		return dbError(err)
	}
	nextDesc := stripAttachmentMarkup(description, itemNumber, attachmentID)
	nextSol := stripAttachmentMarkup(solution, itemNumber, attachmentID)
	if nextDesc != description || nextSol != solution {
		if _, err = db.ExecContext(ctx, `UPDATE items SET description=?, solution=? WHERE id=?`, nextDesc, nextSol, itemID); err != nil {
			return err
		}
	}
	rows, err := db.QueryContext(ctx, `SELECT id, body FROM item_comments WHERE item_id=? FOR UPDATE`, itemID)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		id   int64
		body string
	}
	var list []row
	for rows.Next() {
		var rr row
		if err = rows.Scan(&rr.id, &rr.body); err != nil {
			return err
		}
		list = append(list, rr)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, rr := range list {
		next := stripAttachmentMarkup(rr.body, itemNumber, attachmentID)
		if next == rr.body {
			continue
		}
		if _, err = db.ExecContext(ctx, `UPDATE item_comments SET body=? WHERE id=?`, next, rr.id); err != nil {
			return err
		}
	}
	return nil
}

// Attachment path helpers for tests / FE contract.
func AttachmentContentPath(itemNumber, attachmentID int64) string {
	return "/api/items/by-number/" + strconv.FormatInt(itemNumber, 10) + "/attachments/" + strconv.FormatInt(attachmentID, 10) + "/content"
}

func BuildAttachmentMarkup(itemNumber, attachmentID int64, alt string) string {
	return "![" + sanitizeAttachmentName(alt, "image") + "](" + AttachmentContentPath(itemNumber, attachmentID) + ")"
}

func BuildFileAttachmentMarkup(itemNumber, attachmentID int64, name string) string {
	return "[" + sanitizeAttachmentName(name, "file") + "](" + AttachmentContentPath(itemNumber, attachmentID) + ")"
}
