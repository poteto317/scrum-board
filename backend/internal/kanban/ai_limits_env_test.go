package kanban

import "testing"

func TestParseAILimitsDefaults(t *testing.T) {
	got := ParseAILimits(func(string) string { return "" })
	want := DefaultAILimits()
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	got = ParseAILimits(func(string) string { return "   " })
	if got != want {
		t.Fatalf("whitespace-only: got %+v want %+v", got, want)
	}
}

func TestParseAILimitsRateZeroAndPositive(t *testing.T) {
	got := ParseAILimits(func(k string) string {
		if k == "AI_RATE_LIMIT_PER_MINUTE" {
			return "0"
		}
		return ""
	})
	if got.RatePerMinute != 0 {
		t.Fatalf("rate=%d", got.RatePerMinute)
	}
	got = ParseAILimits(func(k string) string {
		if k == "AI_RATE_LIMIT_PER_MINUTE" {
			return " 12 "
		}
		return ""
	})
	if got.RatePerMinute != 12 {
		t.Fatalf("rate=%d", got.RatePerMinute)
	}
}

func TestParseAILimitsInvalidKeepsDefault(t *testing.T) {
	got := ParseAILimits(func(k string) string {
		switch k {
		case "AI_RATE_LIMIT_PER_MINUTE":
			return "abc"
		case "AI_CHAT_MESSAGE_MAX":
			return "0"
		case "AI_CHAT_HISTORY_TURNS":
			return "-1"
		case "AI_CHAT_MAX_OUTPUT_TOKENS":
			return "x"
		default:
			return ""
		}
	})
	want := DefaultAILimits()
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestParseAILimitsAboveMaxKeepsDefault(t *testing.T) {
	got := ParseAILimits(func(k string) string {
		switch k {
		case "AI_RATE_LIMIT_PER_MINUTE":
			return "10001"
		case "AI_CHAT_MESSAGE_MAX":
			return "100001"
		case "AI_CHAT_HISTORY_TURNS":
			return "501"
		case "AI_CHAT_MAX_OUTPUT_TOKENS":
			return "32001"
		default:
			return ""
		}
	})
	want := DefaultAILimits()
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestParseAILimitsAllSet(t *testing.T) {
	got := ParseAILimits(func(k string) string {
		switch k {
		case "AI_RATE_LIMIT_PER_MINUTE":
			return "5"
		case "AI_CHAT_MESSAGE_MAX":
			return "2000"
		case "AI_CHAT_HISTORY_TURNS":
			return "10"
		case "AI_CHAT_MAX_OUTPUT_TOKENS":
			return "2048"
		default:
			return ""
		}
	})
	if got.RatePerMinute != 5 || got.MessageMax != 2000 || got.HistoryTurns != 10 || got.ChatMaxOutputTokens != 2048 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseAILimitsPerDay(t *testing.T) {
	for raw, want := range map[string]int{"": 20, " 5 ": 5, "0": 0, "10000": 10000, "-1": 20, "abc": 20, "10001": 20} {
		chat := ParseAILimits(func(k string) string { return map[string]string{"AI_CHAT_DAILY_LIMIT": raw}[k] })
		if chat.ChatPerDay != want || chat.FormatPerDay != 20 {
			t.Errorf("chat %q: %+v", raw, chat)
		}
		format := ParseAILimits(func(k string) string { return map[string]string{"AI_FORMAT_DAILY_LIMIT": raw}[k] })
		if format.FormatPerDay != want || format.ChatPerDay != 20 {
			t.Errorf("format %q: %+v", raw, format)
		}
	}
	for raw, want := range map[string]int{"": 200, " 5 ": 5, "0": 0, "10000": 10000, "-1": 200, "abc": 200, "10001": 200} {
		got := ParseAILimits(func(k string) string { return map[string]string{"AI_SELF_SIGNUP_DAILY_LIMIT": raw}[k] })
		if got.SelfSignUpPerDay != want || got.ChatPerDay != 20 || got.FormatPerDay != 20 {
			t.Errorf("self sign-up %q: %+v", raw, got)
		}
	}
}
