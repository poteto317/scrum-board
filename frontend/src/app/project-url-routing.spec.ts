import { Location } from '@angular/common';
import { Component, DestroyRef, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, UrlSerializer } from '@angular/router';
import { firstValueFrom, of, throwError } from 'rxjs';
import type { Api } from './api';
import { urlProjects } from './project-url-names';
import { resolveProjectUrl } from './project-url-resolve';
import { ProjectUrlSerializer } from './project-url-serializer';
import { initProjectUrlSync, syncProjectUrl } from './project-url-sync';

@Component({ template: '' })
class Page {}

const list = [{ id: 1, name: 'ボード A' }];
const encoded = encodeURIComponent('ボード A');

describe('project name in URL', () => {
  let router: Router;
  let location: Location;

  beforeEach(() => {
    urlProjects.set([]);
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: '**', component: Page }]),
        { provide: UrlSerializer, useClass: ProjectUrlSerializer },
      ],
    });
    router = TestBed.inject(Router);
    location = TestBed.inject(Location);
  });

  afterEach(() => urlProjects.set([]));

  const inner = () => router.routerState.snapshot.root.queryParams['project'];

  it('keeps ids inside the app and names in the URL', () => {
    urlProjects.set(list);
    const tree = router.parseUrl(`/items/3?project=${encoded}&x=1#h`);
    expect(tree.queryParams).toEqual({ project: '1', x: '1' });
    expect(router.serializeUrl(tree)).toBe(`/items/3?project=${encoded}&x=1#h`);
    expect(router.serializeUrl(router.createUrlTree(['/'], { queryParams: { project: 1 } }))).toBe(
      `/?project=${encoded}`,
    );
  });

  it('leaves duplicate keys and returnUrl as they are', () => {
    urlProjects.set(list);
    expect(router.parseUrl(`/?project=${encoded}&project=2`).queryParams['project']).toEqual(['ボード A', '2']);
    const login = router.createUrlTree(['/login'], { queryParams: { returnUrl: '/?project=1' } });
    expect(router.parseUrl(router.serializeUrl(login)).queryParams['returnUrl']).toBe('/?project=1');
  });

  it('rewrites an id URL when the list arrives, and follows a rename', async () => {
    await router.navigateByUrl('/items/3?project=1');
    urlProjects.set(list);
    syncProjectUrl(router, location);
    expect(location.path()).toBe(`/items/3?project=${encoded}`);
    urlProjects.set([{ id: 1, name: 'renamed' }]);
    syncProjectUrl(router, location);
    expect(location.path()).toBe('/items/3?project=renamed');
    expect(inner()).toBe('1');
  });

  it('navigates again when a name the screen could not read becomes readable', async () => {
    await router.navigateByUrl(`/items/3?project=${encoded}`);
    expect(inner()).toBe('ボード A');
    urlProjects.set(list);
    syncProjectUrl(router, location);
    await new Promise((resolve) => setTimeout(resolve));
    expect(inner()).toBe('1');
    expect(location.path()).toBe(`/items/3?project=${encoded}`);
  });

  it('copies the list for the URL and clears it on destroy', () => {
    const projects = signal<{ id: number; name: string }[]>([]);
    const loaded = signal(false);
    let destroy = () => {};
    TestBed.runInInjectionContext(() =>
      initProjectUrlSync(projects, loaded, router, location, {
        onDestroy: (fn: () => void) => (destroy = fn),
      } as unknown as DestroyRef),
    );
    urlProjects.set(list);
    TestBed.tick();
    expect(urlProjects()).toEqual(list);
    projects.set(list);
    loaded.set(true);
    TestBed.tick();
    expect(urlProjects()).toEqual(list);
    destroy();
    expect(urlProjects()).toEqual([]);
  });

  it('does not write an old session list back over a newer one after navigating', async () => {
    const projects = signal([{ id: 1, name: 'old-name' }]);
    TestBed.runInInjectionContext(() =>
      initProjectUrlSync(projects, signal(true), router, location, TestBed.inject(DestroyRef)),
    );
    TestBed.tick();
    urlProjects.set([{ id: 1, name: 'new-name' }]);
    await router.navigateByUrl('/backlog?project=new-name');
    TestBed.tick();
    expect(location.path()).toBe('/backlog?project=new-name');
  });

  describe('resolveProjectUrl', () => {
    const api = (listProjects: () => unknown) => ({ listProjects: vi.fn(listProjects) }) as unknown as Api;
    const run = (url: string, stub: Api) => firstValueFrom(resolveProjectUrl(url, stub, router));

    it('redirects to the id URL once the name is known', async () => {
      const result = await run(`/?project=${encoded}`, api(() => of({ projects: list })));
      expect(result).not.toBe(true);
      expect((result as ReturnType<Router['parseUrl']>).queryParams['project']).toBe('1');
    });

    it('passes through unknown names and failures', async () => {
      expect(await run('/?project=nope', api(() => of({ projects: list })))).toBe(true);
      urlProjects.set([]);
      expect(await run('/?project=nope', api(() => throwError(() => new Error('x'))))).toBe(true);
    });

    it('does not load the list for ids or no project', async () => {
      const stub = api(() => of({ projects: list }));
      expect(await run('/?project=1', stub)).toBe(true);
      expect(await run('/backlog', stub)).toBe(true);
      expect(stub.listProjects).not.toHaveBeenCalled();
    });
  });
});
