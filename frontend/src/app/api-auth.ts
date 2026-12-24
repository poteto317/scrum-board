import type { HttpClient } from '@angular/common/http';
import { UserPublic } from './auth';
import { SecurityAuditEvent } from './models';
import type { OAuthProvider } from './oauth-provider';
import type { SignUpInput } from './sign-up-input';

export type FirebasePublicConfig = {
  apiKey: string;
  authDomain: string;
  projectId: string;
};

export type PublicConfig = {
  publicOrigin: string;
  googleClientId?: string;
  githubLogin?: boolean;
  appleLogin?: boolean;
  xLogin?: boolean;
  /** 会員登録を受け付けているときだけ true */
  signup?: boolean;
  /** お試しを受け付けているときだけ true */
  trial?: boolean;
  firebase?: FirebasePublicConfig;
};

export type APIKeyPublic = {
  projectId?: number;
  id: number;
  name: string;
  keyPrefix: string;
  createdAt: string;
  lastUsedAt: string | null;
};

export type APIKeyCreated = APIKeyPublic & {
  apiKey: string;
};

export function authApi(http: HttpClient) {
  return {
    publicConfig() {
      return http.get<PublicConfig>('/api/public-config');
    },
    me() {
      return http.get<UserPublic>('/api/auth/me');
    },
    login(loginName: string, password: string) {
      return http.post<UserPublic>('/api/auth/login', { loginName, password });
    },
    signUp(input: SignUpInput) {
      return http.post<UserPublic>('/api/auth/signup', input);
    },
    startTrial() {
      return http.post<UserPublic>('/api/auth/trial', {});
    },
    googleChallenge() {
      return http.get<{ nonce: string }>('/api/auth/google/challenge');
    },
    googleLogin(idToken: string) {
      return http.post<UserPublic>('/api/auth/google', { idToken });
    },
    googleStatus() {
      return http.get<{ linked: boolean; nonce?: string }>('/api/users/me/google');
    },
    linkGoogle(idToken: string) {
      return http.post<{ linked: boolean }>('/api/users/me/google', { idToken });
    },
    oauthStatus(provider: OAuthProvider['key']) {
      return http.get<{ linked: boolean }>(`/api/users/me/${provider}`);
    },
    oauthLinkStart(provider: OAuthProvider['key']) {
      return http.post<{ url: string }>(`/api/users/me/${provider}/start`, {});
    },
    firebaseLogin(idToken: string) {
      return http.post<UserPublic>('/api/auth/firebase', { idToken });
    },
    listAPIKeys() {
      return http.get<APIKeyPublic[]>('/api/users/me/api-keys');
    },
    createAPIKey(name: string, projectId?: number) {
      const base = '/api/users/me/api-keys';
      const url = projectId === undefined ? base : `${base}/projects/${projectId}`;
      return http.post<APIKeyCreated>(url, { name });
    },
    revokeAPIKey(id: number) {
      return http.delete(`/api/users/me/api-keys/${id}`, { responseType: 'text' });
    },
    logout() {
      return http.post('/api/auth/logout', {}, { responseType: 'text' });
    },
    logoutAll() {
      return http.post('/api/auth/logout-all', {}, { responseType: 'text' });
    },
    changePassword(currentPassword: string, newPassword: string) {
      return http.post<UserPublic>('/api/auth/change-password', {
        currentPassword,
        newPassword,
      });
    },
    listUsers() {
      return http.get<UserPublic[]>('/api/users');
    },
    createUser(input: { loginName: string; password: string; displayName: string; role?: string }) {
      return http.post<UserPublic>('/api/users', input);
    },
    patchUser(
      id: number,
      patch: { displayName?: string; role?: string; disabled?: boolean; password?: string },
    ) {
      return http.patch<UserPublic>(`/api/users/${id}`, patch);
    },
    getSecurityAudit(limit = 50) {
      return http.get<{ events: SecurityAuditEvent[] }>('/api/security-audit', {
        params: { limit: String(limit) },
      });
    },
  };
}
