import { DefaultUrlSerializer, UrlTree } from '@angular/router';
import { projectIdUrlValue, projectUrlValue } from './project-url-names';

/** アプリ内部の project は ID のまま、URL の上だけプロジェクト名にする */
export class ProjectUrlSerializer extends DefaultUrlSerializer {
  override parse(url: string): UrlTree {
    const tree = super.parse(url);
    const value = tree.queryParams['project'];
    if (typeof value === 'string') {
      tree.queryParams = { ...tree.queryParams, project: projectIdUrlValue(value) };
    }
    return tree;
  }

  override serialize(tree: UrlTree): string {
    const value = tree.queryParams['project'];
    const id = typeof value === 'string' || typeof value === 'number' ? String(value) : '';
    if (!/^[1-9]\d*$/.test(id)) return super.serialize(tree);
    const queryParams = { ...tree.queryParams, project: projectUrlValue(Number(id)) };
    return super.serialize(new UrlTree(tree.root, queryParams, tree.fragment));
  }
}
