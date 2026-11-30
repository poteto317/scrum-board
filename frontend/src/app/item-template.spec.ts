import { describe, expect, it } from 'vitest';
import { applyItemTemplate, resolveItemTemplatePlaceholders } from './item-template';

describe('resolveItemTemplatePlaceholders', () => {
  it('replaces literal {{url}} with empty when url omitted or null', () => {
    expect(resolveItemTemplatePlaceholders('see {{url}}', {})).toBe('see ');
    expect(resolveItemTemplatePlaceholders('see {{url}}', { url: null })).toBe('see ');
  });

  it('replaces every {{url}} occurrence', () => {
    expect(resolveItemTemplatePlaceholders('{{url}}-{{url}}', { url: 'u' })).toBe('u-u');
  });

  it('leaves unknown, uppercase, spaced, and unclosed placeholders', () => {
    expect(resolveItemTemplatePlaceholders('{{unknown}}', {})).toBe('{{unknown}}');
    expect(resolveItemTemplatePlaceholders('{{URL}}', { url: 'x' })).toBe('{{URL}}');
    expect(resolveItemTemplatePlaceholders('{{ url }}', { url: 'x' })).toBe('{{ url }}');
    expect(resolveItemTemplatePlaceholders('{{url', { url: 'x' })).toBe('{{url');
  });
});

describe('applyItemTemplate', () => {
  it('clears fields when none is selected', () => {
    expect(applyItemTemplate(null)).toEqual({ title: '', description: '' });
  });

  it('copies title and description templates without placeholders', () => {
    expect(
      applyItemTemplate({
        titleTemplate: '[バグ] ',
        descriptionTemplate: '## 再現手順\n',
      }),
    ).toEqual({ title: '[バグ] ', description: '## 再現手順\n' });
  });

  it('substitutes {{url}} with empty on apply', () => {
    expect(
      applyItemTemplate({
        titleTemplate: '[バグ] {{url}}',
        descriptionTemplate: 'link: {{url}}\n',
      }),
    ).toEqual({ title: '[バグ] ', description: 'link: \n' });
  });
});
