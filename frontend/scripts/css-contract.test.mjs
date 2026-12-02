import assert from 'node:assert/strict';
import { test } from 'node:test';
import { marginIsResetByRule, ruleDeclares, stripCssComments, withoutAtRuleBlocks } from './css-contract.mjs';

const SEL = '.list-filter-query, .list-filter-status';
const normalized = (css) => withoutAtRuleBlocks(css).replace(/\s+/g, ' ').trim();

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

test('withoutAtRuleBlocks: drops @media blocks (with nested rules) and keeps top-level rules', () => {
  const css = '.a { width: auto; }\n@media (min-width: 720px) {\n  .b { width: 1px; }\n  .c { margin: 0; }\n}\n.d { margin: 0; }';
  assert.equal(normalized(css), '.a { width: auto; } .d { margin: 0; }');
});

test('withoutAtRuleBlocks: a rule that only exists inside @media no longer satisfies a contract', () => {
  const css = '@media (min-width: 720px) {\n  .x input { width: auto; }\n}';
  assert.ok(ruleDeclares(css, '.x input', 'width', 'auto'));
  assert.equal(ruleDeclares(withoutAtRuleBlocks(css), '.x input', 'width', 'auto'), false);
});

test('withoutAtRuleBlocks: keeps statement at-rules and a top-level rule after a nested block', () => {
  const css = '@import "a.css";\n@media print { .p { color: red; } }\n.q { width: auto; }';
  assert.equal(normalized(css), '@import "a.css"; .q { width: auto; }');
});

test('withoutAtRuleBlocks: empty input, consecutive at-rules and nested at-rules', () => {
  assert.equal(withoutAtRuleBlocks(''), '');
  assert.equal(normalized('@media a { .a { x: 1; } } @media b { .b { x: 2; } } .c { x: 3; }'), '.c { x: 3; }');
  assert.equal(normalized('@media a { @supports (x: y) { .a { x: 1; } } .b { x: 2; } } .c { x: 3; }'), '.c { x: 3; }');
  assert.equal(normalized('@font-face { font-family: f; } @keyframes k { from { x: 1; } to { x: 2; } } .c { x: 3; }'), '.c { x: 3; }');
});

test('withoutAtRuleBlocks: an @ inside a value is not an at-rule and the next rule survives', () => {
  assert.equal(normalized('.a { content: "@" } .b { width: auto }'), '.a { content: "@" } .b { width: auto }');
  assert.equal(normalized('.a{content:"a@b"}.b{width:auto}'), '.a{content:"a@b"}.b{width:auto}');
});

test('withoutAtRuleBlocks: braces inside strings and semicolons inside strings and an @import url() do not end a block or statement', () => {
  assert.equal(normalized('@media a { .a::after { content: "}"; } .b { width: auto; } } .c { x: 3; }'), '.c { x: 3; }');
  assert.equal(normalized('@import url("a;b.css"); .c { x: 3; }'), '@import url("a;b.css"); .c { x: 3; }');
  assert.equal(normalized('@import url(a;b.css); .c { x: 3; }'), '@import url(a;b.css); .c { x: 3; }');
});

test('withoutAtRuleBlocks: an unclosed block drops everything after it', () => {
  assert.equal(normalized('.a { x: 1; } @media a { .b { x: 2; }'), '.a { x: 1; }');
});

