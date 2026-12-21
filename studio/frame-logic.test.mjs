import { test } from 'node:test';
import assert from 'node:assert/strict';
import { nestingCycle, parseMeta, propStyles, undefinedTags, violationMessage } from './frame-logic.mjs';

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

test('undefinedTags', (t) => table(t, [
  ['정의되지 않은 custom element 태그를 한 번씩 정렬해 알린다', ['post-card', 'sys-bar', 'life-line', 'sys-bar', 'div'], ['post-card'], ['life-line', 'sys-bar']],
  ['모두 정의돼 있으면 빈 목록이다', ['post-card', 'span'], ['post-card'], []],
  ['- 가 없는 HTML 태그는 custom element 가 아니다', ['div', 'svg', 'path'], [], []],
], (tags, defined, want) => assert.deepEqual(undefinedTags(tags, (tag) => defined.includes(tag)), want)));

test('nestingCycle', (t) => table(t, [
  ['자기 자신을 담는 컴포넌트의 순환을 바깥부터 알린다', 'loop-a', ['loop-a'], ['loop-a', 'loop-a']],
  ['다른 컴포넌트를 거쳐 돌아오는 순환도 알린다', 'loop-a', ['loop-b', 'loop-a', 'post-card'], ['loop-a', 'loop-b', 'loop-a']],
  ['같은 컴포넌트를 형제로 여러 번 쓰는 것은 순환이 아니다', 'place-dot', ['post-card'], null],
  ['프레임에 바로 놓인 컴포넌트는 순환이 아니다', 'post-card', [], null],
], (tag, hosts, want) => assert.deepEqual(nestingCycle(tag, hosts), want)));

test('violationMessage', (t) => table(t, [
  ['인라인 이벤트 핸들러를 실행하지 않았다고 알린다', { effectiveDirective: 'script-src-attr', blockedURI: 'inline' }, '스크립트는 실행하지 않는다 (인라인 이벤트 핸들러)'],
  ['인라인 <script> 와 javascript: 주소는 브라우저가 가르지 않아 함께 알린다', { effectiveDirective: 'script-src-elem', blockedURI: 'inline' }, '스크립트는 실행하지 않는다 (<script>, javascript: 주소)'],
  ['외부 주소의 자원은 그 주소와 함께 알린다', { effectiveDirective: 'img-src', blockedURI: 'https://cdn.example/a.png' }, '외부 자원은 불러오지 않는다 (https://cdn.example/a.png)'],
], (event, want) => assert.equal(violationMessage(event), want)));
