package kanban

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	// bcrypt refuses more than this.
	maxPasswordBytes = 72

	msgSignUpLoginName         = "ログイン名は、半角英数字と . _ - の3〜30文字で、先頭と末尾を英数字にしてください。"
	msgSignUpPasswordShort     = "パスワードは8文字以上にしてください。"
	msgSignUpPasswordLong      = "パスワードが長すぎます（半角で72文字、日本語で24文字ほどまで）。"
	msgSignUpPasswordLoginName = "ログイン名と同じパスワードは使えません。"
	msgSignUpDisplayName       = "表示名は80文字以内の、表示できる文字で入力してください。"
)

// signUpLoginName is stricter than the names an admin may give: only ASCII, so that no letter of
// another script can look like one of someone else's name.
var signUpLoginName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,28}[a-z0-9]$`)

// normalizeSignUp returns the account to create, or what the person has to correct. The password is
// kept as it is.
func normalizeSignUp(loginName, password, displayName string) (in UserCreateInput, problem string) {
	loginName = strings.ToLower(strings.TrimSpace(loginName))
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = loginName
	}
	switch {
	case !signUpLoginName.MatchString(loginName):
		return UserCreateInput{}, msgSignUpLoginName
	case validatePasswordLength(password) != nil:
		return UserCreateInput{}, msgSignUpPasswordShort
	case len(password) > maxPasswordBytes:
		return UserCreateInput{}, msgSignUpPasswordLong
	case strings.EqualFold(password, loginName):
		return UserCreateInput{}, msgSignUpPasswordLoginName
	case !displayableName(displayName):
		return UserCreateInput{}, msgSignUpDisplayName
	}
	return UserCreateInput{LoginName: loginName, Password: password, DisplayName: displayName}, ""
}

// Characters that break or reverse the text around them, and characters that show nothing by themselves.
var (
	disruptiveChars = []*unicode.RangeTable{unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control}
	invisibleChars  = []*unicode.RangeTable{
		unicode.White_Space, unicode.Cf, unicode.Mn, unicode.Me,
		unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector,
	}
)

const brailleBlank = '\u2800'

// displayableName reports whether other members can be shown name: not too long, nothing that breaks
// or reverses the text around it, and at least one visible character.
func displayableName(name string) bool {
	visible := false
	for _, r := range name {
		if unicode.In(r, disruptiveChars...) {
			return false
		}
		if r != brailleBlank && !unicode.In(r, invisibleChars...) {
			visible = true
		}
	}
	return visible && len([]rune(name)) <= maxDisplayNameLength
}

var lookAlikes = strings.NewReplacer(".", "", "_", "", "-", "", "0", "o", "1", "l", "i", "l")

// loginNameSignature is equal for names that are easy to mistake for each other.
func loginNameSignature(name string) string {
	return lookAlikes.Replace(strings.ToLower(name))
}

var reservedLoginNames = []string{
	"admin", "administrator", "root", "system", "support", "staff", "official", "moderator", "security", "scrumboard",
}

// loginNameUnavailable reports whether a person may not take name: it is reserved, or easy to mistake
// for one of existing.
func loginNameUnavailable(name string, existing []string) bool {
	signature := loginNameSignature(name)
	same := func(other string) bool { return loginNameSignature(other) == signature }
	return slices.ContainsFunc(reservedLoginNames, same) || slices.ContainsFunc(existing, same)
}
