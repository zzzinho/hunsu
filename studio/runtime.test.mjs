import { test } from 'node:test';
import assert from 'node:assert/strict';
import { canvasScale, frameInfo, parseMeta, propStyles, scopeTokens, undefinedTags } from './runtime.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

test('parseMeta', (t) => table(t, [
  ['상태 목록과 CSS 변수로 넘길 속성을 읽는다', '{"states": ["fresh", "fading"], "props": {"remain": "%"}}', { states: ['fresh', 'fading'], props: { remain: '%' } }],
  ['빠진 항목은 빈 값이다', '{"states": ["on"]}', { states: ['on'], props: {} }],
  ['메타가 없는 컴포넌트는 상태도 속성도 없다', null, { states: [], props: {} }],
  ['JSON 이 아니면 이유와 함께 거부한다', '{states: []}', /메타 JSON 을 읽지 못했다/],
  ['상태가 목록이 아니면 거부한다', '{"states": "on"}', /states 는 목록이어야 한다/],
], (text, want) => {
  if (want instanceof RegExp) assert.throws(() => parseMeta(text), want);
  else assert.deepEqual(parseMeta(text), want);
}));

test('propStyles', (t) => table(t, [
  ['인스턴스 속성 값에 단위를 붙여 CSS 변수로 넘긴다', { remain: '%', ext: '%' }, { remain: '80', ext: '14' }, { '--remain': '80%', '--ext': '14%' }],
  ['단위가 빈 속성은 값 그대로 넘긴다', { tone: '' }, { tone: 'warm' }, { '--tone': 'warm' }],
  ['인스턴스에 없는 속성은 지울 변수로 null 이다', { remain: '%' }, {}, { '--remain': null }],
  ['선언하지 않은 속성은 넘기지 않는다', {}, { remain: '80' }, {}],
], (props, attrs, want) => assert.deepEqual(propStyles(props, attrs), want)));

test('scopeTokens', (t) => table(t, [
  [':root 의 토큰을 프레임 안에만 적용되게 바꾼다', ':root {\n  --space-1: 4px;\n}', ':host {\n  --space-1: 4px;\n}'],
  ['여러 :root 규칙을 모두 바꾼다', ':root{--a:1}\n@media (prefers-color-scheme: dark) { :root{--a:2} }', ':host{--a:1}\n@media (prefers-color-scheme: dark) { :host{--a:2} }'],
  ['빈 토큰 파일은 빈 글이다', '', ''],
], (css, want) => assert.equal(scopeTokens(css), want)));

test('canvasScale', (t) => table(t, [
  ['프레임이 화면보다 좁으면 그대로 그린다', [393, 360], 32, 2000, 1],
  ['프레임 줄이 화면보다 넓으면 한 줄에 들어오게 줄인다', [400, 400, 400, 400], 32, 896, 0.5],
  ['아주 좁은 화면에서도 절반보다 작게 줄이지 않고 줄을 바꾼다', [400, 400, 400, 400], 32, 400, 0.5],
  ['프레임이 없으면 배율은 1 이다', [], 32, 800, 1],
], (widths, gap, available, want) => assert.equal(canvasScale(widths, gap, available), want)));

test('undefinedTags', (t) => table(t, [
  ['정의되지 않은 custom element 태그를 한 번씩 정렬해 알린다', ['post-card', 'sys-bar', 'life-line', 'sys-bar', 'div'], ['post-card'], ['life-line', 'sys-bar']],
  ['모두 정의돼 있으면 빈 목록이다', ['post-card', 'span'], ['post-card'], []],
  ['- 가 없는 HTML 태그는 custom element 가 아니다', ['div', 'svg', 'path'], [], []],
], (tags, defined, want) => assert.deepEqual(undefinedTags(tags, (tag) => defined.includes(tag)), want)));

test('frameInfo', (t) => table(t, [
  ['프레임의 이름과 크기를 읽는다', { name: '홈', width: '393', height: '852' }, 'home', { label: '홈 · 393×852', width: 393, height: 852 }],
  ['이름이 없으면 파일 이름을 쓴다', { width: '360', height: '800' }, 'home', { label: 'home · 360×800', width: 360, height: 800 }],
  ['크기가 숫자가 아니면 이유와 함께 거부한다', { name: '홈', width: 'wide', height: '852' }, 'home', /width·height 는 양수여야 한다/],
  ['크기가 없으면 거부한다', { name: '홈' }, 'home', /width·height 는 양수여야 한다/],
], (attrs, file, want) => {
  if (want instanceof RegExp) assert.throws(() => frameInfo(attrs, file), want);
  else assert.deepEqual(frameInfo(attrs, file), want);
}));
