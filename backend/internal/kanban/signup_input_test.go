package kanban

import (
	"strings"
	"testing"
)

func TestNormalizeSignUp(t *testing.T) {
	const pass = "correct horse"
	for _, tc := range []struct {
		name, login, password, display string
		want                           UserCreateInput
		problem                        string
	}{
		{name: "lowercases and trims the name", login: " Taro ", password: pass, display: " 太郎 ", want: UserCreateInput{LoginName: "taro", DisplayName: "太郎"}},
		{name: "display name falls back", login: "taro", password: pass, display: " 　 ", want: UserCreateInput{LoginName: "taro", DisplayName: "taro"}},
		{name: "3 characters", login: "a.b", password: pass, want: UserCreateInput{LoginName: "a.b", DisplayName: "a.b"}},
		{name: "30 characters", login: strings.Repeat("a", 30), password: pass, want: UserCreateInput{LoginName: strings.Repeat("a", 30), DisplayName: strings.Repeat("a", 30)}},
		{name: "keeps spaces of the password", login: "taro", password: "  1234  ", want: UserCreateInput{LoginName: "taro", DisplayName: "taro"}},
		{name: "72 bytes", login: "taro", password: strings.Repeat("あ", 24), want: UserCreateInput{LoginName: "taro", DisplayName: "taro"}},
		{name: "joined emoji", login: "taro", password: pass, display: "👩‍💻", want: UserCreateInput{LoginName: "taro", DisplayName: "👩‍💻"}},
		{name: "80 emoji", login: "taro", password: pass, display: strings.Repeat("😀", 80), want: UserCreateInput{LoginName: "taro", DisplayName: strings.Repeat("😀", 80)}},

		{name: "2 characters", login: "ab", password: pass, problem: msgSignUpLoginName},
		{name: "31 characters", login: strings.Repeat("a", 31), password: pass, problem: msgSignUpLoginName},
		{name: "leading sign", login: "-ab", password: pass, problem: msgSignUpLoginName},
		{name: "trailing sign", login: "ab.", password: pass, problem: msgSignUpLoginName},
		{name: "trailing newline inside", login: "ab\nc", password: pass, problem: msgSignUpLoginName},
		{name: "Japanese", login: "たろう", password: pass, problem: msgSignUpLoginName},
		{name: "Cyrillic a", login: "\u0430dmin", password: pass, problem: msgSignUpLoginName},
		{name: "space", login: "a b", password: pass, problem: msgSignUpLoginName},
		{name: "7 characters", login: "taro", password: "1234567", problem: msgSignUpPasswordShort},
		{name: "75 bytes", login: "taro", password: strings.Repeat("あ", 25), problem: msgSignUpPasswordLong},
		{name: "73 bytes", login: "taro", password: strings.Repeat("a", 73), problem: msgSignUpPasswordLong},
		{name: "password is the name", login: "taro.yamada", password: "TARO.yamada", problem: msgSignUpPasswordLoginName},
		{name: "81 characters", login: "taro", password: pass, display: strings.Repeat("a", 81), problem: msgSignUpDisplayName},
		{name: "newline", login: "taro", password: pass, display: "a\nb", problem: msgSignUpDisplayName},
		{name: "text direction", login: "taro", password: pass, display: "a\u202eb", problem: msgSignUpDisplayName},
		{name: "line separator", login: "taro", password: pass, display: "a\u2028b", problem: msgSignUpDisplayName},
		{name: "zero width only", login: "taro", password: pass, display: "\u200b", problem: msgSignUpDisplayName},
		{name: "Hangul filler only", login: "taro", password: pass, display: "\u3164", problem: msgSignUpDisplayName},
		{name: "blank Braille only", login: "taro", password: pass, display: "\u2800", problem: msgSignUpDisplayName},
		{name: "variation selector only", login: "taro", password: pass, display: "\ufe0f", problem: msgSignUpDisplayName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, problem := normalizeSignUp(tc.login, tc.password, tc.display)
			if problem != tc.problem {
				t.Fatalf("problem %q, want %q", problem, tc.problem)
			}
			want := tc.want
			if tc.problem == "" {
				want.Password = tc.password
			}
			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestLoginNameUnavailable(t *testing.T) {
	existing := []string{"Taro", "jiro", "花子"}
	for name, want := range map[string]bool{
		"taro": true, "tar0": true, "t.a-r_o": true, "j1ro": true, "jlro": true, // easy to mistake for one that exists
		"admin": true, "adm1n": true, "s-y-s-t-e-m": true, // reserved
		"taroo": false, "saburo": false, "adminton": false,
	} {
		if got := loginNameUnavailable(name, existing); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}
