package kanban

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestOptionalJSONField(t *testing.T) {
	for _, tt := range []struct {
		raw   json.RawMessage
		value string
		state jsonFieldState
	}{
		{nil, "", jsonAbsent},
		{json.RawMessage(`null`), "", jsonNull},
		{json.RawMessage(`"a"`), "a", jsonValue},
		{json.RawMessage(`""`), "", jsonValue},
		{json.RawMessage(`1`), "", jsonInvalid},
	} {
		value, state := optionalJSONField[string](tt.raw)
		if value != tt.value || state != tt.state {
			t.Errorf("optionalJSONField(%s) = %q, %v, want %q, %v", tt.raw, value, state, tt.value, tt.state)
		}
	}
}

func TestParseItemPatch(t *testing.T) {
	str := func(s string) *string { return &s }
	yes := true
	due := time.Date(2026, 11, 17, 8, 30, 45, 0, time.UTC)
	wantDue, err := NormalizeDueAt("2026-11-17T08:30:45Z")
	if err != nil || wantDue.Equal(due) {
		t.Fatalf("the fixture must show the truncation: %v %v", wantDue, err)
	}
	for _, tt := range []struct {
		name, body string
		want       ItemPatch
		msg        string
	}{
		{"nothing", `{}`, ItemPatch{}, msgNoChange},
		{"null closeReason is absent", `{"closeReason":null}`, ItemPatch{}, msgNoChange},
		{"null dueAt clears it", `{"dueAt":null}`, ItemPatch{ClearDueAt: true}, ""},
		{"dueAt is normalized", `{"dueAt":"2026-11-17T08:30:45Z"}`, ItemPatch{DueAt: &wantDue}, ""},
		{"title is trimmed", `{"title":"  a  "}`, ItemPatch{Title: str("a")}, ""},
		{"assignee is normalized", `{"assignee":"claude"}`, ItemPatch{Assignee: str("Claude")}, ""},
		{"closeReason is normalized", `{"closeReason":" r "}`, ItemPatch{CloseReason: str("r")}, ""},
		{"favorite", `{"favorite":true}`, ItemPatch{Favorite: &yes}, ""},
		{"empty relatedItems is a change", `{"relatedItems":[]}`, ItemPatch{RelatedItems: &[]RelatedItem{}}, ""},
		{"empty labelIds is a change", `{"labelIds":[]}`, ItemPatch{LabelIDs: &[]int64{}}, ""},
		{"relatedItems survives a later failure", `{"relatedItems":[],"assignee":null}`, ItemPatch{RelatedItems: &[]RelatedItem{}}, msgInvalidAssignee},
		{"null relatedItems", `{"relatedItems":null}`, ItemPatch{}, msgInvalidRelated},
		{"null favorite", `{"favorite":null}`, ItemPatch{}, msgInvalidFavorite},
		{"empty dueAt", `{"dueAt":""}`, ItemPatch{}, msgInvalidDueAt},
	} {
		var body itemPatchBody
		if err := json.Unmarshal([]byte(tt.body), &body); err != nil {
			t.Fatal(err)
		}
		got, msg := parseItemPatch(body)
		if msg != tt.msg {
			t.Errorf("%s: message = %q, want %q", tt.name, msg, tt.msg)
		}
		if tt.msg != msgNoChange && !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: patch = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
