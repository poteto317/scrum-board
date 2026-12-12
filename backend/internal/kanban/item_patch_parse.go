package kanban

// Pure parsing of the PATCH /api/items/{id} body into an ItemPatch. The caller handles HTTP and the store.

import (
	"encoding/json"
	"strings"
)

type itemPatchBody struct {
	ColumnID        *int64          `json:"columnId"`
	ProjectID       *int64          `json:"projectId"`
	Title           *string         `json:"title"`
	Description     *string         `json:"description"`
	Solution        *string         `json:"solution"`
	PRURLs          *[]string       `json:"prUrls"`
	RelatedItems    json.RawMessage `json:"relatedItems"`
	Assignee        json.RawMessage `json:"assignee"`
	CloseReason     json.RawMessage `json:"closeReason"`
	Favorite        json.RawMessage `json:"favorite"`
	DueAt           json.RawMessage `json:"dueAt"`
	ViewAccess      json.RawMessage `json:"viewAccess"`
	EditAccess      json.RawMessage `json:"editAccess"`
	ViewUserIDs     json.RawMessage `json:"viewUserIds"`
	EditUserIDs     json.RawMessage `json:"editUserIds"`
	ACL             json.RawMessage `json:"acl"`
	CreatedByUserID json.RawMessage `json:"createdByUserId"`
	LabelIDs        json.RawMessage `json:"labelIds"`
}

// hasAccessKeys reports access settings, which only the ACL endpoint changes.
func (b itemPatchBody) hasAccessKeys() bool {
	return len(b.ViewAccess) > 0 || len(b.EditAccess) > 0 || len(b.ViewUserIDs) > 0 ||
		len(b.EditUserIDs) > 0 || len(b.ACL) > 0 || len(b.CreatedByUserID) > 0
}

type jsonFieldState int

const (
	jsonAbsent jsonFieldState = iota
	jsonNull
	jsonValue
	jsonInvalid
)

// optionalJSONField tells a missing key, null, a value and a value of the wrong type apart.
// What null means is the caller's choice. The value is the zero value unless the state is jsonValue.
func optionalJSONField[T any](raw json.RawMessage) (T, jsonFieldState) {
	var value, zero T
	switch {
	case len(raw) == 0:
		return zero, jsonAbsent
	case string(raw) == "null":
		return zero, jsonNull
	case json.Unmarshal(raw, &value) != nil:
		return zero, jsonInvalid
	}
	return value, jsonValue
}

// parseItemPatch checks the fields in a fixed order and returns the first rejection message. On a
// rejection the patch is partial and must not be saved: its pointer fields may still be unchecked.
// It is returned so that the caller can check the permission on RelatedItems before it reports a
// later field.
func parseItemPatch(body itemPatchBody) (ItemPatch, string) {
	p := ItemPatch{ColumnID: body.ColumnID, ProjectID: body.ProjectID, Title: body.Title, Description: body.Description, Solution: body.Solution, PRURLs: body.PRURLs}
	for _, parse := range []func(itemPatchBody, *ItemPatch) string{
		parseRelatedItemsField, parseAssigneeField, parseCloseReasonField, parseFavoriteField, parseDueAtField, parseLabelIDsField,
	} {
		if msg := parse(body, &p); msg != "" {
			return p, msg
		}
	}
	if p == (ItemPatch{}) {
		return p, msgNoChange
	}
	msg := normalizeItemPatchValues(&p)
	return p, msg
}

func parseRelatedItemsField(body itemPatchBody, p *ItemPatch) string {
	raw, state := optionalJSONField[[]RelatedItem](body.RelatedItems)
	if state == jsonAbsent {
		return ""
	}
	value, valid := normalizeRelatedItems(raw)
	if state != jsonValue || !valid {
		return msgInvalidRelated
	}
	p.RelatedItems = &value
	return ""
}

func parseAssigneeField(body itemPatchBody, p *ItemPatch) string {
	raw, state := optionalJSONField[string](body.Assignee)
	if state == jsonAbsent {
		return ""
	}
	value, valid := NormalizeAssignee(raw)
	if state != jsonValue || !valid {
		return msgInvalidAssignee
	}
	p.Assignee = &value
	return ""
}

// parseCloseReasonField treats null like a missing key.
func parseCloseReasonField(body itemPatchBody, p *ItemPatch) string {
	raw, state := optionalJSONField[string](body.CloseReason)
	if state == jsonAbsent || state == jsonNull {
		return ""
	}
	value, valid := NormalizeCloseReason(raw)
	if state != jsonValue || !valid {
		return msgInvalidCloseReason
	}
	p.CloseReason = &value
	return ""
}

func parseFavoriteField(body itemPatchBody, p *ItemPatch) string {
	value, state := optionalJSONField[bool](body.Favorite)
	if state == jsonAbsent {
		return ""
	}
	if state != jsonValue {
		return msgInvalidFavorite
	}
	p.Favorite = &value
	return ""
}

// parseDueAtField treats null as "clear the due date".
func parseDueAtField(body itemPatchBody, p *ItemPatch) string {
	raw, state := optionalJSONField[string](body.DueAt)
	switch state {
	case jsonAbsent:
		return ""
	case jsonNull:
		p.ClearDueAt = true
		return ""
	}
	if state != jsonValue || raw == "" {
		return msgInvalidDueAt
	}
	value, err := NormalizeDueAt(raw)
	if err != nil {
		return msgInvalidDueAt
	}
	p.DueAt = &value
	return ""
}

func parseLabelIDsField(body itemPatchBody, p *ItemPatch) string {
	ids, present, msg := parseItemLabelIDs(body.LabelIDs)
	if msg == "" && present {
		p.LabelIDs = &ids
	}
	return msg
}

// normalizeItemPatchValues checks the pointer fields taken straight from the body. PRURLs and Title
// are also replaced with their normalized values.
func normalizeItemPatchValues(p *ItemPatch) string {
	if p.PRURLs != nil {
		value, valid := normalizePRURLs(*p.PRURLs)
		if !valid {
			return msgInvalidPRURL
		}
		p.PRURLs = &value
	}
	if p.Title != nil {
		value := strings.TrimSpace(*p.Title)
		if !validTitle(value) {
			return msgInvalidTitle
		}
		p.Title = &value
	}
	switch {
	case p.Description != nil && !validDescription(*p.Description):
		return msgInvalidDescription
	case p.Solution != nil && !validDescription(*p.Solution):
		return msgInvalidSolution
	case p.ColumnID != nil && *p.ColumnID <= 0:
		return msgInvalidColumn
	case p.ProjectID != nil && *p.ProjectID <= 0:
		return msgInvalidProject
	}
	return ""
}
