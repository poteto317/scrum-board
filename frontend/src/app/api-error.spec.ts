import { describe, expect, it } from 'vitest';
import { HttpErrorResponse } from '@angular/common/http';
import { errorMessage, isNotFound, serverErrorMessage } from './api-error';
describe('API error presentation', () => {
  it('preserves the server message and falls back for disconnected requests', () => {
    expect(errorMessage({ error: { message: '同じ名前の列がすでにあります。' } })).toBe(
      '同じ名前の列がすでにあります。',
    );
    expect(errorMessage({ status: 0 })).toContain('通信に失敗');
    expect(errorMessage(null)).toContain('通信に失敗');
    expect(errorMessage(null, '読み込みに失敗しました。')).toBe('読み込みに失敗しました。');
    expect(errorMessage({ status: 0 }, '保存に失敗しました。')).toBe('保存に失敗しました。');
    expect(errorMessage({ error: { message: 'サーバ' } }, '読み込みに失敗しました。')).toBe(
      'サーバ',
    );
    expect(errorMessage({ error: { message: '' } }, '読み込みに失敗しました。')).toBe(
      '読み込みに失敗しました。',
    );
    expect(errorMessage({ error: { message: 123 } }, '読み込みに失敗しました。')).toBe(
      '読み込みに失敗しました。',
    );
  });

  it('surfaces plain Error.message (Firebase sign-in) for the login UI', () => {
    expect(errorMessage(new Error('ログインに失敗しました。'))).toBe('ログインに失敗しました。');
  });

  it('tells a 404 response from every other failure', () => {
    expect(isNotFound({ status: 404 })).toBe(true);
    expect(isNotFound({ status: 404, error: { message: '会話が見つかりません。' } })).toBe(true);
    expect(isNotFound({ status: 500 })).toBe(false);
    expect(isNotFound({ status: 0 })).toBe(false);
    expect(isNotFound({ status: '404' })).toBe(false);
    expect(isNotFound(null)).toBe(false);
    expect(isNotFound(undefined)).toBe(false);
    expect(isNotFound(new Error('x'))).toBe(false);
  });
});

describe('serverErrorMessage', () => {
  it('returns the message the server sent', () => {
    const err = new HttpErrorResponse({
      status: 503,
      error: { message: '添付ストレージが設定されていません。' },
    });
    expect(serverErrorMessage(err)).toBe('添付ストレージが設定されていません。');
  });

  it('returns undefined for a network error, a plain Error or a missing message', () => {
    expect(serverErrorMessage(new HttpErrorResponse({ status: 0 }))).toBeUndefined();
    expect(serverErrorMessage(new Error('fail'))).toBeUndefined();
    expect(
      serverErrorMessage(new HttpErrorResponse({ status: 500, error: { message: '' } })),
    ).toBeUndefined();
    expect(serverErrorMessage(null)).toBeUndefined();
    expect(
      serverErrorMessage(new HttpErrorResponse({ status: 500, error: { message: { code: 1 } } })),
    ).toBeUndefined();
  });
});
