package kanban

import (
	"errors"
	"net/http"
)

// What the list filter and the header menu share: both are kept per user and project.

// errViewSettingsUser cannot happen through HTTP: the handlers ask for a login first.
var errViewSettingsUser = errors.New("view settings are saved for a user")

// viewSettingsProject is the project a list filter or a header menu is saved for. It answers 400 itself.
func (h handler) viewSettingsProject(w http.ResponseWriter, r *http.Request) (int64, bool) {
	projectID, err := h.resolveQueryProjectID(r)
	if err == nil && projectID == 0 {
		err = ErrProject // the user has no project
	}
	if err != nil {
		fail(w, err)
		return 0, false
	}
	return projectID, true
}
