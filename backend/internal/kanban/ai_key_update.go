package kanban

import (
	"context"
	"strings"
)

type keyResult int

const (
	keyUnavailable keyResult = iota
	keySaved
	keyProtected
	keyRejected
)

func validKeyFormat(provider, key string) bool {
	return strings.HasPrefix(key, "sk-") && len(key) >= 10 && len(key) <= 1024 && (provider == AIProviderClaude) == strings.HasPrefix(key, "sk-ant-") && strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) < 0
}

func (h handler) storedKeyState(ctx context.Context, provider string, store AIKeyStore) keyState {
	if store == nil {
		return keyDisabled
	}
	key, err := store.ReadForUpdate(ctx)
	if err != nil {
		return keyUnknown
	}
	if key == "" {
		return keyMissing
	}
	if !validKeyFormat(provider, key) {
		return keyUnknown
	}
	return h.probeKey(ctx, provider, key)
}

type aiKeyLocker interface {
	lockAIKey(context.Context, string) (func(), error)
}

func (h handler) replaceKey(ctx context.Context, provider string, store AIKeyStore, key string) keyResult {
	locker, ok := h.repo.(aiKeyLocker)
	if !ok || store == nil {
		return keyUnavailable
	}
	release, err := locker.lockAIKey(ctx, provider)
	if err != nil {
		return keyUnavailable
	}
	defer release()
	switch h.storedKeyState(ctx, provider, store) {
	case keyActive:
		return keyProtected
	case keyMissing, keyInvalid:
	default:
		return keyUnavailable
	}
	switch h.probeKey(ctx, provider, key) {
	case keyInvalid:
		return keyRejected
	case keyActive:
	default:
		return keyUnavailable
	}
	if store.Save(ctx, key) != nil {
		return keyUnavailable
	}
	return keySaved
}
