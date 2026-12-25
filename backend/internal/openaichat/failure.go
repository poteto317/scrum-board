package openaichat

import (
	"encoding/json"
	"io"
	"net/http"

	"scrumboard/internal/aicall"
)

const maxErrorBytes = 64 << 10

// apiError is OpenAI's error object. Its message is left out on purpose.
type apiError struct {
	Code string `json:"code"`
	Type string `json:"type"`
}

// knownCodes are the error codes that may be logged: they tell a wrong key, an empty balance and
// a wrong model name apart. The value is true when the code means "too much for now", which an
// HTTP answer says with 429.
var knownCodes = map[string]bool{
	"rate_limit_exceeded":               true,
	"slow_down":                         true,
	"insufficient_quota":                true,
	"credit_balance_exhausted":          true,
	"organization_spend_limit_exceeded": true,
	"project_spend_limit_exceeded":      true,
	"api_key_spend_limit_exceeded":      true,
	"organization_usage_limit_exceeded": true,
	"invalid_api_key":                   false,
	"model_not_found":                   false,
	"unsupported_parameter":             false,
	"context_length_exceeded":           false,
	"invalid_json_schema":               false,
	"invalid_encrypted_content":         false,
	"invalid_prompt":                    false,
	"server_is_overloaded":              false,
	"server_error":                      false,
}

// knownCode is the code this package tells apart: a known one, "other", or "" when the error has
// none. It is logged, and eventFailure takes the kind of failure from it.
func (e *apiError) knownCode() string {
	if e == nil || e.Code == "" && e.Type == "" {
		return ""
	}
	for _, code := range []string{e.Code, e.Type} {
		if _, known := knownCodes[code]; known {
			return code
		}
	}
	return "other"
}

// statusFailure is the failure of an answer other than 200.
func statusFailure(res *http.Response) *aicall.Failure {
	f := &aicall.Failure{Kind: aicall.KindOfStatus(res.StatusCode), Status: res.StatusCode}
	if res.StatusCode < http.StatusBadRequest { // a redirect, which is not followed
		f.Kind = aicall.KindServer
		return f
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBytes))
	var body struct {
		Error *apiError `json:"error"`
	}
	if json.Unmarshal(raw, &body) == nil {
		f.Code = body.Error.knownCode()
	}
	return f
}

// eventFailure is the failure of a call that failed after its 200.
func eventFailure(e *apiError) *aicall.Failure {
	code := e.knownCode()
	if knownCodes[code] {
		return &aicall.Failure{Kind: aicall.KindRateLimit, Code: code}
	}
	return &aicall.Failure{Kind: aicall.KindServer, Code: code}
}

func incompleteFailure(reason string) *aicall.Failure {
	switch reason {
	case "max_output_tokens":
		return &aicall.Failure{Kind: aicall.KindTruncated}
	case "content_filter":
		return &aicall.Failure{Kind: aicall.KindRefusal}
	default:
		return &aicall.Failure{Kind: aicall.KindInvalidOutput}
	}
}
