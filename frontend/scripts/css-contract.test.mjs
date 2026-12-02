import assert from 'node:assert/strict';
import { test } from 'node:test';
import { marginIsResetByRule, ruleDeclares, stripCssComments } from './css-contract.mjs';

const SEL = '.list-filter-query, .list-filter-status';

test('stripCssComments removes block comments', () => {
  assert.equal(stripCssComments('a{/* margin: 0; */}'), 'a{}');
});

test('accepts a margin: 0 reset', () => {
  assert.ok(marginIsResetByRule(`${SEL} {\n  margin: 0;\n}`, SEL));
});

test('accepts margin: 0 !important, no trailing semicolon and varied selector spacing', () => {
  assert.ok(marginIsResetByRule('.list-filter-query ,\n.list-filter-status { margin: 0 !important }', SEL));
});

test('accepts four longhands set to 0', () => {
  const css = `${SEL} { margin-top: 0; margin-right: 0; margin-bottom: 0; margin-left: 0; }`;
  assert.ok(marginIsResetByRule(css, SEL));
});

test('rejects a later shorthand that restores the global label margin', () => {
  assert.equal(marginIsResetByRule(`${SEL} { margin: 0; margin: 23px 0 10px; }`, SEL), false);
});

test('rejects a later longhand that restores a side', () => {
  assert.equal(marginIsResetByRule(`${SEL} { margin: 0; margin-top: 23px; }`, SEL), false);
});

test('rejects a later rule with the same selector list that restores margin', () => {
  assert.equal(marginIsResetByRule(`${SEL} { margin: 0; }\n${SEL} { margin-bottom: 10px; }`, SEL), false);
});

test('rejects a commented-out declaration', () => {
  assert.equal(marginIsResetByRule(`${SEL} {\n  /* margin: 0; */\n}`, SEL), false);
});

test('rejects a different selector list (prefix or missing member)', () => {
  assert.equal(marginIsResetByRule('.app .list-filter-query, .list-filter-status { margin: 0; }', SEL), false);
  assert.equal(marginIsResetByRule('.list-filter-query { margin: 0; }', SEL), false);
});

test('rejects a missing rule and a partial reset', () => {
  assert.equal(marginIsResetByRule('.other { margin: 0; }', SEL), false);
  assert.equal(marginIsResetByRule(`${SEL} { margin-top: 0; }`, SEL), false);
});

test('finds the rule right after an at-rule opening brace', () => {
  assert.ok(marginIsResetByRule(`@media (max-width: 600px) { ${SEL} { margin: 0; } }`, SEL));
});

test('shorthand with 2 to 4 values is expanded per side', () => {
  assert.ok(marginIsResetByRule(`${SEL} { margin: 0 0; }`, SEL));
  assert.ok(marginIsResetByRule(`${SEL} { margin: 0 0 0; }`, SEL));
  assert.equal(marginIsResetByRule(`${SEL} { margin: 0 8px; }`, SEL), false);
});

test('accepts zero with a unit but not a non-zero value that starts with 0', () => {
  assert.ok(marginIsResetByRule(`${SEL} { margin: 0px; }`, SEL));
  assert.ok(marginIsResetByRule(`${SEL} { margin: 0.0rem 0 +0em 0; }`, SEL));
  assert.equal(marginIsResetByRule(`${SEL} { margin: 0.5rem; }`, SEL), false);
  assert.equal(marginIsResetByRule(`${SEL} { margin: 0 10px; }`, SEL), false);
});

test('ruleDeclares: final value of a property in the exact selector rule', () => {
  assert.ok(ruleDeclares('.a { white-space: nowrap; }', '.a', 'white-space', 'nowrap'));
  assert.ok(ruleDeclares('.a { white-space: nowrap }', '.a', 'white-space', 'nowrap'));
  assert.ok(ruleDeclares('.a { width: 100%; flex: none; width: auto; }', '.a', 'width', 'auto'));
  assert.ok(ruleDeclares('.a { flex: none !important; }', '.a', 'flex', 'none'));
});

test('ruleDeclares: rejects a later override, another selector, a similar property and comments', () => {
  assert.equal(ruleDeclares('.a { white-space: nowrap; white-space: normal; }', '.a', 'white-space', 'nowrap'), false);
  assert.equal(ruleDeclares('.a { width: auto; }\n.a { width: 100%; }', '.a', 'width', 'auto'), false);
  assert.equal(ruleDeclares('.a-disabled { width: auto; }', '.a', 'width', 'auto'), false);
  assert.equal(ruleDeclares('.x .a { width: auto; }', '.a', 'width', 'auto'), false);
  assert.equal(ruleDeclares('.a { min-width: auto; }', '.a', 'width', 'auto'), false);
  assert.equal(ruleDeclares('.a { /* width: auto; */ }', '.a', 'width', 'auto'), false);
  assert.equal(ruleDeclares('.a input { width: auto; }', '.a', 'width', 'auto'), false);
});
