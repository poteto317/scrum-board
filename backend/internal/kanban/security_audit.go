package kanban

import (
	"log/slog"
	"strings"
)

const securityAuditMsg = "security audit"

// securityAudit writes a structured security event for Cloud Logging.
// Callers must not pass passwords, request bodies, or other secrets in attrs.
func securityAudit(level slog.Level, event, outcome string, attrs ...any) {
	args := make([]any, 0, 4+len(attrs))
	args = append(args, "event", event, "outcome", outcome)
	args = append(args, attrs...)
	slog.Log(nil, level, securityAuditMsg, args...)
}

func auditAuthLoginWarn(outcome, authMethod, loginName, clientIP string) {
	attrs := []any{"auth_method", authMethod, "client_ip", clientIP}
	if loginName != "" {
		attrs = append(attrs, "login_name", loginName)
	}
	securityAudit(slog.LevelWarn, "auth.login", outcome, attrs...)
}

func auditAuthLoginSuccess(authMethod, loginName, clientIP string, actorUserID int64) {
	securityAudit(slog.LevelInfo, "auth.login", "success",
		"auth_method", authMethod,
		"login_name", strings.ToLower(loginName),
		"client_ip", clientIP,
		"actor_user_id", actorUserID,
	)
}

func auditUserCreate(actorID int64, clientIP string, created User) {
	securityAudit(slog.LevelInfo, "user.create", "success",
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"target_user_id", created.ID,
		"login_name", strings.ToLower(created.LoginName),
		"role", created.Role,
	)
}

// The events of the accounts people create themselves.
const (
	signUpEvent = "auth.signup"
	trialEvent  = "auth.trial"
)

func auditAccountCreated(event string, created User, clientIP string) {
	securityAudit(slog.LevelInfo, event, "success",
		"client_ip", clientIP,
		"target_user_id", created.ID,
		"login_name", created.LoginName,
	)
}

func auditAccountRefused(event, code, clientIP string) {
	securityAudit(slog.LevelWarn, event, "failure", "reason", code, "client_ip", clientIP)
}

// auditUserUpdateIfNeeded emits user.update when a privilege-related field actually changed.
func auditUserUpdateIfNeeded(actorID int64, clientIP string, before, after User, roleTouched, disabledTouched, passwordTouched, firebaseUIDTouched bool) {
	roleChanged := roleTouched && before.Role != after.Role
	disabledChanged := disabledTouched && before.Disabled != after.Disabled
	passwordChanged := passwordTouched
	firebaseUIDChanged := firebaseUIDTouched && !firebaseUIDPtrsEqual(before.FirebaseUID, after.FirebaseUID)
	if !roleChanged && !disabledChanged && !passwordChanged && !firebaseUIDChanged {
		return
	}
	auditUserUpdateSuccess(actorID, clientIP, after, roleChanged, disabledChanged, passwordChanged, firebaseUIDChanged)
}

func auditUserUpdateSuccess(actorID int64, clientIP string, after User, roleChanged, disabledChanged, passwordChanged, firebaseUIDChanged bool) {
	securityAudit(slog.LevelInfo, "user.update", "success",
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"target_user_id", after.ID,
		"role_changed", roleChanged,
		"disabled_changed", disabledChanged,
		"password_changed", passwordChanged,
		"firebase_uid_changed", firebaseUIDChanged,
		"role", after.Role,
		"disabled", after.Disabled,
	)
}

func firebaseUIDPtrsEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func auditAPIKeyCreate(actorID, keyID int64, clientIP, keyPrefix string) {
	securityAudit(slog.LevelInfo, "api_key.create", "success",
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"api_key_id", keyID,
		"key_prefix", keyPrefix,
	)
}

func auditAPIKeyRevoke(actorID, keyID int64, clientIP string) {
	securityAudit(slog.LevelInfo, "api_key.revoke", "success",
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"api_key_id", keyID,
	)
}

// auditProjectMember records event project.member.add or project.member.remove.
func auditProjectMember(event string, actorID, projectID, targetUserID int64, clientIP string) {
	securityAudit(slog.LevelInfo, event, "success",
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"project_id", projectID,
		"target_user_id", targetUserID,
	)
}

// auditProjectInvitation records one of the project.member.invite events. The login name that was typed is
// never logged: it may be anything.
func auditProjectInvitation(event string, actorID, projectID, invitationID int64, clientIP string, attrs ...any) {
	securityAudit(slog.LevelInfo, event, "success", append([]any{
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"project_id", projectID,
		"invitation_id", invitationID,
	}, attrs...)...)
}

func auditItemACLUpdate(actorID, itemID int64, clientIP, viewAccess, editAccess string, viewUserCount, editUserCount int) {
	securityAudit(slog.LevelInfo, "item.acl.update", "success",
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"item_id", itemID,
		"view_access", viewAccess,
		"edit_access", editAccess,
		"view_user_count", viewUserCount,
		"edit_user_count", editUserCount,
	)
}

func auditAICreditsUpdate(actorID int64, clientIP string, unlimited bool, limitTokens *int64) {
	attrs := []any{
		"actor_user_id", actorID,
		"client_ip", clientIP,
		"unlimited", unlimited,
	}
	if unlimited {
		attrs = append(attrs, "limit_tokens", nil)
	} else if limitTokens != nil {
		attrs = append(attrs, "limit_tokens", *limitTokens)
	}
	securityAudit(slog.LevelInfo, "ai.credits.update", "success", attrs...)
}
