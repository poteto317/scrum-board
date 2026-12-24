package kanban

import (
	"errors"
	"net/http"
	"time"
)

// signUpRefusal is an answer to a sign-up that did not create an account.
type signUpRefusal struct {
	status  int
	code    string
	message string
}

var (
	signUpClosed          = signUpRefusal{403, "signup_disabled", "会員登録は受け付けていません。"}
	signUpTooManyAttempts = signUpRefusal{429, "signup_attempts", "試行回数が上限に達しました。15分ほど待ってから、もう一度お試しください。"}
)

// signUpRefusals maps the errors of SignUpUser to the answers.
var signUpRefusals = []struct {
	err     error
	refusal signUpRefusal
}{
	// The same words for a taken, a similar and a reserved name.
	{ErrLoginNameTaken, signUpRefusal{409, "login_name_taken", "そのログイン名は使えません。別の名前にしてください。"}},
	{ErrSignUpNetworkLimit, signUpRefusal{429, "signup_network_limit", "このネットワークからの登録は、1日の上限に達しました。明日以降にお試しください。"}},
	{ErrSignUpDailyLimit, signUpRefusal{429, "signup_daily_limit", "本日の登録の受け付けは終了しました。明日以降にお試しください。"}},
	{ErrSignUpBusy, signUpRefusal{503, "signup_busy", "登録が混み合っています。少し待ってから、もう一度お試しください。"}},
}

func (s signUpRefusal) reply(w http.ResponseWriter) {
	replyCode(w, s.status, s.code, s.message)
}

// signUp creates a member account for anyone and logs them in.
func (h handler) signUp(w http.ResponseWriter, r *http.Request) {
	if !h.signUpConfig.Enabled {
		signUpClosed.reply(w)
		return
	}
	now := h.now().UTC()
	ip := clientIP(r)
	if !h.signUpAllowed(w, ip, now) {
		return
	}
	var in struct {
		LoginName   string `json:"loginName"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if !decode(w, r, &in) {
		return
	}
	account, problem := normalizeSignUp(in.LoginName, in.Password, in.DisplayName)
	if problem != "" {
		replyCode(w, 400, "invalid", problem)
		return
	}
	network := rateLimitIPBucket(ip)
	if !h.signUps.begin(network) {
		failSignUp(w, ErrSignUpBusy, ip)
		return
	}
	defer h.signUps.end(network)
	// Again, now that no other sign-up of the network can fail in between.
	if !h.signUpAllowed(w, ip, now) {
		return
	}
	quota := SignUpQuota{PerNetwork: signUpsPerNetwork, PerDay: h.signUpConfig.PerDay}
	user, err := h.repo.SignUpUser(r.Context(), account, network, quota, now)
	if err != nil {
		if errors.Is(err, ErrLoginNameTaken) {
			h.signUpAttempts.RecordFailure("", ip, now)
		}
		failSignUp(w, err, ip)
		return
	}
	auditSignUpSuccess(user, ip)
	h.issueSessionAndReply(w, r, user, "signup", now, http.StatusCreated)
}

// signUpAllowed refuses a network that asked for too many names in vain. Only names that are not
// available count: trying many of them would tell who has an account.
func (h handler) signUpAllowed(w http.ResponseWriter, ip string, now time.Time) bool {
	if h.signUpAttempts.Allow("", ip, now) {
		return true
	}
	auditSignUpRefused(signUpTooManyAttempts.code, ip)
	signUpTooManyAttempts.reply(w)
	return false
}

func failSignUp(w http.ResponseWriter, err error, ip string) {
	for _, known := range signUpRefusals {
		if errors.Is(err, known.err) {
			auditSignUpRefused(known.refusal.code, ip)
			known.refusal.reply(w)
			return
		}
	}
	fail(w, err)
}
