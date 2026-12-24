export type SignUpInput = { loginName: string; password: string; displayName: string };

/** 欄ごとの直し方（誤りが無ければ null） */
export type SignUpProblems = Record<keyof SignUpInput, string | null>;

const LOGIN_NAME = /^[a-z0-9][a-z0-9._-]{1,28}[a-z0-9]$/;

/** 送る前に分かる誤り。サーバーの signup_input.go と同じ決まりのうち、画面でよくあるもの。 */
export function signUpProblems({ loginName, password, displayName }: SignUpInput): SignUpProblems {
  const name = loginName.trim().toLowerCase();
  return {
    loginName: LOGIN_NAME.test(name)
      ? null
      : 'ログイン名は、半角英数字と . _ - の3〜30文字で、先頭と末尾を英数字にしてください。',
    password: passwordProblem(password, name),
    displayName:
      [...displayName.trim()].length > 80
        ? '表示名は80文字以内の、表示できる文字で入力してください。'
        : null,
  };
}

function passwordProblem(password: string, loginName: string): string | null {
  if ([...password].length < 8) return 'パスワードは8文字以上にしてください。';
  if (new TextEncoder().encode(password).length > 72) {
    return 'パスワードが長すぎます（半角で72文字、日本語で24文字ほどまで）。';
  }
  if (password.toLowerCase() === loginName) return 'ログイン名と同じパスワードは使えません。';
  return null;
}
