import { test } from 'node:test';
import assert from 'node:assert/strict';
import { renderInput, sameInput } from './contract.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const project = (over) => ({
  tokens: ':root{--a:1}',
  components: new Map([['app-button', '<text-label></text-label>'], ['text-label', '<b></b>'], ['sys-bar', '<i></i>']]),
  frames: new Map([['home', '<app-button></app-button>'], ['about', '<sys-bar></sys-bar>']]),
  ...over,
});

test('renderInput', (t) => table(t, [
  ['렌더러에 프레임 하나와 토큰, 그 프레임이 쓰는 컴포넌트를 준다', project(), 'home', {
    frame: { file: 'frames/home.html', src: '<app-button></app-button>' },
    tokens: ':root{--a:1}',
    components: [{ name: 'app-button', src: '<text-label></text-label>' }, { name: 'text-label', src: '<b></b>' }],
  }],
  ['읽지 못한 컴포넌트는 없는 것으로 준다', project({ components: new Map() }), 'home', {
    frame: { file: 'frames/home.html', src: '<app-button></app-button>' }, tokens: ':root{--a:1}', components: [],
  }],
], (p, frame, want) => assert.deepEqual(renderInput(p, frame), want)));

test('sameInput: 무엇이 바뀌면 home 과 about 가운데 어느 프레임을 다시 그리는가', (t) => {
  const { components, frames } = project();
  return table(t, [
    ['바뀐 것이 없으면 아무것도 다시 그리지 않는다', {}, []],
    ['컴포넌트가 바뀌면 직접 쓰는 프레임만 다시 그린다', { components: new Map([...components, ['sys-bar', '<u></u>']]) }, ['about']],
    ['다른 컴포넌트를 거쳐 쓰는 프레임도 다시 그린다', { components: new Map([...components, ['text-label', '<u></u>']]) }, ['home']],
    ['쓰는 프레임이 없는 컴포넌트가 생기면 아무것도 다시 그리지 않는다', { components: new Map([...components, ['new-one', '<u></u>']]) }, []],
    ['토큰이 바뀌면 모두 다시 그린다', { tokens: ':root{--a:2}' }, ['home', 'about']],
    ['프레임이 바뀌면 그 프레임만 다시 그린다', { frames: new Map([...frames, ['about', '<sys-bar label="b"></sys-bar>']]) }, ['about']],
  ], (over, want) => {
    const redrawn = [...frames.keys()].filter((name) => !sameInput(renderInput(project(), name), renderInput(project(over), name)));
    assert.deepEqual(redrawn, want);
  });
});
