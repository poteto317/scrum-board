package kanban

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

const (
	// trialStartTimeout leaves time to answer within RequestTimeout.
	trialStartTimeout = RequestTimeout - 3*time.Second
	// trialPurgesPerStart is how many trials that ended a new one deletes, should the job be late.
	trialPurgesPerStart = 3
)

var trialClosed = accountRefusal{403, "trial_disabled", "お試しは受け付けていません。"}

var trialRefusals = accountRefusals{
	{ErrTrialNetworkLimit, accountRefusal{429, "trial_network_limit", "このネットワークからのお試しは、1日の上限に達しました。明日以降にお試しください。"}},
	{ErrTrialDailyLimit, accountRefusal{429, "trial_daily_limit", "本日のお試しの受け付けは終了しました。明日以降にお試しください。"}},
	{ErrTrialBusy, accountRefusal{503, "trial_busy", "お試しの準備が混み合っています。少し待ってから、もう一度お試しください。"}},
}

// startTrial creates a temporary account with sample data for anyone and logs them in.
func (h handler) startTrial(w http.ResponseWriter, r *http.Request) {
	if !h.trialConfig.Enabled {
		trialClosed.reply(w)
		return
	}
	if !decode(w, r, &struct{}{}) {
		return
	}
	now := h.now().UTC()
	ip := clientIP(r)
	network := rateLimitIPBucket(ip)
	if !h.trials.begin(network) {
		trialRefusals.fail(w, ErrTrialBusy, trialEvent, ip)
		return
	}
	defer h.trials.end(network)
	user, err := h.prepareTrial(r.Context(), network, now)
	if err != nil {
		trialRefusals.fail(w, err, trialEvent, ip)
		return
	}
	auditAccountCreated(trialEvent, user, ip)
	h.issueSessionAndReply(w, r, user, "trial", now, http.StatusCreated)
}

// prepareTrial goes on when the client is gone. A trial whose sample fails counts too and is left to the
// purge: otherwise starting and hanging up again and again would get past the limits.
func (h handler) prepareTrial(ctx context.Context, network string, now time.Time) (User, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), trialStartTimeout)
	defer cancel()
	if _, err := h.repo.PurgeTrials(ctx, &now, trialPurgesPerStart); err != nil {
		slog.Error("purge trials before a new one", "error", err)
	}
	user, err := h.repo.StartTrial(ctx, network, AccountQuota{PerNetwork: trialsPerNetwork, PerDay: h.trialConfig.PerDay}, now)
	if err != nil {
		return User{}, err
	}
	if err := createTrialSample(ctx, h.repo, user, now); err != nil {
		return User{}, err
	}
	return user, nil
}

// purgeTrials deletes the trials that ended, or all of them once trials are off.
func (h handler) purgeTrials(w http.ResponseWriter, r *http.Request) {
	ctx, ok := h.requireJobRunnerAuth(w, r)
	if !ok {
		return
	}
	var endedBy *time.Time
	if h.trialConfig.Enabled {
		now := h.now().UTC()
		endedBy = &now
	}
	n, err := h.repo.PurgeTrials(ctx, endedBy, 0)
	if err != nil {
		slog.Error("purge trials", "purged", n, "error", err)
		fail(w, err)
		return
	}
	reply(w, 200, map[string]int64{"purged": n})
}

func registerTrialRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("POST /api/auth/trial", h.startTrial)
	mux.HandleFunc("POST /api/trials/purge", h.purgeTrials)
}
