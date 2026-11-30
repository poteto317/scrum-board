package kanban

import (
	"encoding/json"
	"strings"
)

const msgTemplateIDInvalid = "templateId は正の整数で指定してください。"

// resolveItemTemplatePlaceholders matches FE resolveItemTemplatePlaceholders:
// only the literal "{{url}}" is replaced (with empty string when url is empty).
// {{URL}}, {{ url }}, and unclosed forms are left unchanged.
func resolveItemTemplatePlaceholders(text, url string) string {
	return strings.ReplaceAll(text, "{{url}}", url)
}

// applyItemTemplateFields is the BE counterpart of FE applyItemTemplate (url always "").
func applyItemTemplateFields(t ItemTemplate) (title, description string) {
	return resolveItemTemplatePlaceholders(t.TitleTemplate, ""),
		resolveItemTemplatePlaceholders(t.DescriptionTemplate, "")
}

// parseOptionalTemplateID: omit → unset; null / non-positive / non-integer → error message.
func parseOptionalTemplateID(raw json.RawMessage) (id int64, set bool, errMsg string) {
	if len(raw) == 0 {
		return 0, false, ""
	}
	if string(raw) == "null" {
		return 0, false, msgTemplateIDInvalid
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false, msgTemplateIDInvalid
	}
	v, err := n.Int64()
	if err != nil || v <= 0 {
		return 0, false, msgTemplateIDInvalid
	}
	return v, true, ""
}
