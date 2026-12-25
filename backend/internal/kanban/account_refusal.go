package kanban

import (
	"errors"
	"net/http"
)

// accountRefusal is an answer to a sign-up or a trial that did not create an account.
type accountRefusal struct {
	status  int
	code    string
	message string
}

func (a accountRefusal) reply(w http.ResponseWriter) {
	replyCode(w, a.status, a.code, a.message)
}

// accountRefusals maps errors to answers.
type accountRefusals []struct {
	err     error
	refusal accountRefusal
}

// fail answers with the refusal of err and records it, or else as any other failure.
func (known accountRefusals) fail(w http.ResponseWriter, err error, event, ip string) {
	for _, k := range known {
		if errors.Is(err, k.err) {
			auditAccountRefused(event, k.refusal.code, ip)
			k.refusal.reply(w)
			return
		}
	}
	fail(w, err)
}
