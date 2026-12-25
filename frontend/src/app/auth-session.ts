import { Injectable, inject, signal } from '@angular/core';
import { Observable, catchError, finalize, map, share, tap, throwError } from 'rxjs';
import { Api } from './api';
import { BoardConditionalFetcher } from './board-conditional-fetcher';
import { errorMessage } from './api-error';
import { UserPublic, isUnauthorized } from './auth';
import { LabelsSession } from './labels-session';
import { ProjectBoardCache } from './project-board-cache';
import { ProjectSession } from './project-session';
import type { SignUpInput } from './sign-up-input';
import { UsersSession } from './users-session';

export type AuthStatus = 'unknown' | 'authenticated' | 'anonymous' | 'error';

@Injectable({ providedIn: 'root' })
export class AuthSession {
  private readonly api = inject(Api);
  private readonly usersSession = inject(UsersSession);
  private readonly projectBoardCache = inject(ProjectBoardCache);
  private readonly boardFetcher = inject(BoardConditionalFetcher);
  private readonly projectSession = inject(ProjectSession);
  private readonly labelsSession = inject(LabelsSession);

  readonly user = signal<UserPublic | null>(null);
  readonly status = signal<AuthStatus>('unknown');
  readonly loadError = signal('');
  /** In-flight only — successful /me is not cached so guards re-validate dead sessions. */
  private meInflight: Observable<UserPublic | null> | null = null;
  private meGeneration = 0;
  /** Whose data the sessions hold. A 401 empties `user` but leaves that data here. */
  private subjectId: number | null = null;

  /** Clears FE auth/users state on logout or subject switch. */
  clearSubject() {
    this.meGeneration++;
    this.meInflight = null;
    this.subjectId = null;
    this.user.set(null);
    this.status.set('anonymous');
    this.loadError.set('');
    this.usersSession.clear();
    this.projectBoardCache.clear();
    this.boardFetcher.clear();
    this.projectSession.clearSubjectState();
    this.labelsSession.clear();
  }

  ensureMe(options?: { force?: boolean }): Observable<UserPublic | null> {
    if (options?.force) {
      this.meInflight = null;
    }
    if (this.meInflight) return this.meInflight;
    const generation = ++this.meGeneration;
    this.meInflight = this.api.me().pipe(
      tap((user) => {
        if (generation !== this.meGeneration) return;
        // Someone else logged in, in another tab: nothing of the previous user may stay here.
        const replaced = this.subjectId != null && this.subjectId !== user.id;
        if (replaced) this.clearSubject();
        this.subjectId = user.id;
        this.user.set(user);
        this.status.set('authenticated');
        this.loadError.set('');
        if (replaced) this.projectSession.load();
      }),
      map((user) => user),
      catchError((err) => {
        if (generation !== this.meGeneration) {
          return throwError(() => err);
        }
        if (isUnauthorized(err)) {
          this.user.set(null);
          this.status.set('anonymous');
          this.loadError.set('');
          return throwError(() => err);
        }
        this.status.set('error');
        this.loadError.set(errorMessage(err));
        return throwError(() => err);
      }),
      finalize(() => {
        if (generation === this.meGeneration) this.meInflight = null;
      }),
      // Coalesce concurrent ensureMe; clear on complete so dead sessions are rechecked.
      share({ resetOnRefCountZero: true }),
    );
    return this.meInflight;
  }

  login(loginName: string, password: string): Observable<UserPublic> {
    return this.startSession(this.api.login(loginName, password));
  }

  /** アカウントを作り、そのままログインする */
  signUp(input: SignUpInput): Observable<UserPublic> {
    return this.startSession(this.api.signUp(input));
  }

  /** 一時アカウントと見本を作り、そのままログインする */
  startTrial(): Observable<UserPublic> {
    return this.startSession(this.api.startTrial());
  }

  loginWithFirebase(idToken: string): Observable<UserPublic> {
    return this.startSession(this.api.firebaseLogin(idToken));
  }

  loginWithGoogle(idToken: string): Observable<UserPublic> {
    return this.startSession(this.api.googleLogin(idToken));
  }

  private startSession(request: Observable<UserPublic>) {
    return request.pipe(
      tap((user) => {
        this.clearSubject();
        this.subjectId = user.id;
        this.user.set(user);
        this.status.set('authenticated');
        this.loadError.set('');
      }),
    );
  }

  logout(): Observable<void> {
    return this.api.logout().pipe(
      tap(() => this.clearSubject()),
      map(() => undefined),
      catchError((err) => {
        this.clearSubject();
        return throwError(() => err);
      }),
    );
  }

  logoutAll(): Observable<void> {
    return this.api.logoutAll().pipe(
      tap(() => this.clearSubject()),
      map(() => undefined),
      catchError((err) => {
        this.clearSubject();
        return throwError(() => err);
      }),
    );
  }

  isAdmin(): boolean {
    return this.user()?.role === 'admin';
  }
}
