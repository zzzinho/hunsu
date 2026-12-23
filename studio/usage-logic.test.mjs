import { test } from 'node:test';
import assert from 'node:assert/strict';
import { framesUsing, usedComponents } from './usage-logic.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const components = new Map([
  ['post-card', '<template><user-badge data-node="badge"></user-badge></template>'],
  ['user-badge', '<template><b>이름</b></template>'],
  ['sys-bar', '<template><i>막대</i></template>'],
  ['loop-a', '<template><loop-b></loop-b></template>'],
  ['loop-b', '<template><loop-a></loop-a></template>'],
]);

test('usedComponents', (t) => table(t, [
  ['프레임이 직접 쓰는 컴포넌트와 그것을 거쳐 쓰는 컴포넌트를 모두 찾는다', '<hunsu-frame><post-card></post-card></hunsu-frame>', ['post-card', 'user-badge']],
  ['서로를 담는 컴포넌트에서도 끝난다', '<loop-a></loop-a>', ['loop-a', 'loop-b']],
  ['대문자로 쓴 태그도 HTML 처럼 같은 컴포넌트다', '<Sys-Bar></Sys-Bar>', ['sys-bar']],
  ['주석 안의 태그는 쓰는 것이 아니다', '<!-- <post-card> 를 뺐다 --><sys-bar></sys-bar>', ['sys-bar']],
  ['프로젝트에 없는 컴포넌트는 넣지 않는다', '<x-missing></x-missing>', []],
  ['이름이 앞부분만 같은 컴포넌트와 헷갈리지 않는다', '<sys-bar-wide></sys-bar-wide>', []],
], (src, want) => assert.deepEqual([...usedComponents(src, components)].sort(), want)));

test('framesUsing', (t) => {
  const project = { components, frames: new Map([['home', '<post-card></post-card>'], ['about', '<sys-bar></sys-bar>'], ['profile', '<user-badge></user-badge>']]) };
  return table(t, [
    ['다른 컴포넌트를 거쳐 쓰는 프레임까지 순서대로 알린다', 'user-badge', ['home', 'profile']],
    ['쓰는 프레임이 없으면 빈 목록이다', 'loop-a', []],
  ], (name, want) => assert.deepEqual(framesUsing(name, project), want));
});
