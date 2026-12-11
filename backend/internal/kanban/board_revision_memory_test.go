package kanban

import (
	"context"
	"errors"
)

var _ BoardRevisioner = (*memoryRepo)(nil)

// BoardRevision counts the read and can be made to fail (revisionReadFail).
func (m *memoryRepo) BoardRevision(context.Context) (int64, error) {
	m.revisionReads.Add(1)
	if m.revisionReadFail.Load() {
		return 0, errors.New("revision read failed")
	}
	return m.revision.Load(), nil
}

// BumpBoardRevision fails when ctx is already canceled, like a real database call would,
// so a test can tell that a bump used the request's context.
func (m *memoryRepo) BumpBoardRevision(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.revisionBumpFail.Load() {
		return errors.New("revision bump failed")
	}
	m.revisionBumps.Add(1)
	m.revision.Add(1)
	return nil
}
