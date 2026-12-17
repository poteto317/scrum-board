package kanban

import (
	"net/http"
	"time"
)

// attachmentContentSlotWait is how long GET content may wait for a free slot by default.
const attachmentContentSlotWait = 3 * time.Second

// attachmentSlotNoWait means do not queue for a slot (POST upload: immediate 503 when busy).
const attachmentSlotNoWait time.Duration = 0

const (
	attachmentSlotBusyMsg   = "添付処理が混雑しています。しばらくしてから再度お試しください。"
	attachmentSlotCancelMsg = "リクエストがキャンセルされました。"
)

// contentSlotWait is how long GET content may wait for a free slot. The zero value of the field is
// the default; a negative value (what WithAttachmentSlotWait stores for d <= 0) means do not wait,
// which is attachmentSlotNoWait's meaning, not this field's 0.
func (h handler) contentSlotWait() time.Duration {
	if h.attachmentSlotWait == 0 {
		return attachmentContentSlotWait
	}
	return h.attachmentSlotWait
}

// withAttachmentSlot runs fn while holding one attachment concurrency slot.
// wait <= 0: non-blocking (default → busy 503). wait > 0: block until a slot, cancel, or wait elapses.
func (h handler) withAttachmentSlot(w http.ResponseWriter, r *http.Request, wait time.Duration, fn func()) {
	if h.attachmentSlots == nil {
		fn()
		return
	}
	if wait <= 0 {
		select {
		case h.attachmentSlots <- struct{}{}:
			defer func() { <-h.attachmentSlots }()
			fn()
		case <-r.Context().Done():
			reply(w, http.StatusServiceUnavailable, map[string]string{"message": attachmentSlotCancelMsg})
		default:
			reply(w, http.StatusServiceUnavailable, map[string]string{"message": attachmentSlotBusyMsg})
		}
		return
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case h.attachmentSlots <- struct{}{}:
			defer func() { <-h.attachmentSlots }()
			fn()
			return
		case <-r.Context().Done():
			reply(w, http.StatusServiceUnavailable, map[string]string{"message": attachmentSlotCancelMsg})
			return
		case <-timer.C:
			// Prefer cancel; else one last non-blocking try (timer and slot may both be ready).
			if r.Context().Err() != nil {
				reply(w, http.StatusServiceUnavailable, map[string]string{"message": attachmentSlotCancelMsg})
				return
			}
			select {
			case h.attachmentSlots <- struct{}{}:
				defer func() { <-h.attachmentSlots }()
				fn()
			default:
				reply(w, http.StatusServiceUnavailable, map[string]string{"message": attachmentSlotBusyMsg})
			}
			return
		}
	}
}
