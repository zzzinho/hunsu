import { test } from 'node:test';
import assert from 'node:assert/strict';
import { keyAction } from './keys.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const page = { zoom: 1, typing: false, prompt: false, dialog: false };
const typing = { ...page, typing: true };
const prompt = { ...typing, prompt: true };

test('keyAction', (t) => table(t, [
  ['⌘ 와 확대 키로 확대·축소한다', { key: '=', metaKey: true }, page, ['zoom', 1.25]],
  ['Ctrl 로도 ⌘ 단축키를 쓴다', { key: '=', ctrlKey: true }, page, ['zoom', 1.25]],
  ['⌘\\ 로 렌더만 보기를 켜고 끈다', { key: '\\', metaKey: true }, page, ['panel', 'focus']],
  ['⌘ 와 다른 키는 가로채지 않는다', { key: 's', metaKey: true }, page, null],
  ['도구 키로 도구를 고른다', { key: 'h' }, page, ['tool', 'hand']],
  ['Esc 로 선택을 푼다', { key: 'Escape' }, page, ['clear']],
  ['요청 입력창에서도 Esc 로 선택을 푼다', { key: 'Escape' }, prompt, ['clear']],
  ['한글을 조합하는 중의 Esc 는 가로채지 않는다', { key: 'Escape', isComposing: true }, prompt, null],
  ['글을 쓰는 중의 Esc 는 가로채지 않는다', { key: 'Escape' }, typing, null],
  ['글을 쓰는 중에는 도구 키를 가로채지 않는다', { key: 'h' }, typing, null],
  ['Alt 와 함께 누른 키는 가로채지 않는다', { key: 'h', altKey: true }, page, null],
  ['대화 상자 안에서는 단축키를 쓰지 않는다', { key: '=', metaKey: true }, { ...page, dialog: true }, null],
  ['단축키가 아닌 키는 가로채지 않는다', { key: 'x' }, page, null],
], (event, context, want) => assert.deepEqual(keyAction(event, context), want)));
