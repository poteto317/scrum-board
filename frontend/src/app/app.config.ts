import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter, UrlSerializer } from '@angular/router';
import { provideHttpClient, withInterceptors, withXhr } from '@angular/common/http';
import { routes } from './app.routes';
import { credentialsInterceptor } from './credentials.interceptor';
import { apiWriteInterceptor } from './api-write.interceptor';
import { projectAccessInterceptor } from './project-access.interceptor';
import { ProjectUrlSerializer } from './project-url-serializer';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideRouter(routes),
    { provide: UrlSerializer, useClass: ProjectUrlSerializer },
    provideHttpClient(
      withXhr(),
      withInterceptors([credentialsInterceptor, apiWriteInterceptor, projectAccessInterceptor]),
    ),
  ],
};
