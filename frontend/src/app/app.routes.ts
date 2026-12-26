import { Routes } from '@angular/router';
import type { ItemDetail } from './item-detail';
import type { ItemSolution } from './item-solution';
import type { ProjectTechPage } from './project-tech';
import type { SprintDetail } from './sprint-detail';
import { authGuard, guestGuard } from './auth.guard';
import { NEEDS_PROJECT } from './needs-project';

export const routes: Routes = [
  {
    path: 'login',
    loadComponent: () => import('./login').then((m) => m.Login),
    canActivate: [guestGuard],
  },
  {
    path: 'signup',
    loadComponent: () => import('./sign-up').then((m) => m.SignUp),
    canActivate: [guestGuard],
  },
  {
    path: '',
    loadComponent: () => import('./board').then((m) => m.Board),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'backlog',
    loadComponent: () => import('./backlog').then((m) => m.Backlog),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'roadmap',
    loadComponent: () => import('./roadmap').then((m) => m.Roadmap),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'sprints',
    loadComponent: () => import('./sprints').then((m) => m.Sprints),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'sprints/:id',
    loadComponent: () => import('./sprint-detail').then((m) => m.SprintDetail),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
    // App removes the outlet when no project is left, so there may be no component to ask.
    canDeactivate: [(component: SprintDetail | null) => component?.canLeave() ?? true],
  },
  {
    path: 'trash',
    loadComponent: () => import('./trash').then((m) => m.Trash),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'archive',
    loadComponent: () => import('./archive').then((m) => m.Archive),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'users',
    loadComponent: () => import('./users').then((m) => m.UsersPage),
    canActivate: [authGuard],
  },
  {
    path: 'projects',
    loadComponent: () => import('./projects').then((m) => m.ProjectsPage),
    canActivate: [authGuard],
  },
  {
    path: 'projects/:id/tech',
    loadComponent: () => import('./project-tech').then((m) => m.ProjectTechPage),
    canActivate: [authGuard],
    canDeactivate: [(component: ProjectTechPage) => component.canLeave()],
  },
  {
    path: 'recurring',
    loadComponent: () => import('./recurring').then((m) => m.RecurringPage),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'coverage',
    loadComponent: () => import('./coverage').then((m) => m.CoveragePage),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'perf',
    loadComponent: () => import('./perf').then((m) => m.PerfPage),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'code-lines',
    loadComponent: () => import('./code-lines').then((m) => m.CodeLinesPage),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'settings',
    loadComponent: () => import('./settings').then((m) => m.SettingsPage),
    canActivate: [authGuard],
  },
  {
    path: 'item-templates',
    loadComponent: () => import('./item-templates').then((m) => m.ItemTemplatesPage),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'weekly-report',
    loadComponent: () => import('./weekly-report').then((m) => m.WeeklyReportPage),
    canActivate: [authGuard],
  },
  {
    path: 'ai-chat',
    loadComponent: () => import('./ai-chat-page').then((m) => m.AiChatPage),
    canActivate: [authGuard],
    data: NEEDS_PROJECT,
  },
  {
    path: 'items/:number/solution',
    loadComponent: () => import('./item-solution').then((m) => m.ItemSolution),
    canActivate: [authGuard],
    canDeactivate: [(component: ItemSolution) => component.canLeave()],
  },
  {
    path: 'items/:number',
    loadComponent: () => import('./item-detail').then((m) => m.ItemDetail),
    canActivate: [authGuard],
    canDeactivate: [(component: ItemDetail) => component.canLeave()],
  },
  { path: 'cards/:number', redirectTo: 'items/:number', pathMatch: 'full' },
  { path: '**', redirectTo: '' },
];
