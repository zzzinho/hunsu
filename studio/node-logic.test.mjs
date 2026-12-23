import { test } from 'node:test';
import assert from 'node:assert/strict';
import { animationPhase, nodeText, relativeRect, unionRect, visibleStyle } from './node-logic.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const inherited = { color: 'rgb(0, 0, 0)', 'font-size': '16px', 'font-weight': '400' };

test('visibleStyle', (t) => table(t, [
  ['기본값이 아닌 값만 남긴다', { display: 'flex', gap: '4px', position: 'static', opacity: '1', padding: '0px 8px' }, false, { display: 'flex', gap: '4px', padding: '0px 8px' }],
  ['부모에게서 물려받은 값 그대로면 뺀다', { color: 'rgb(0, 0, 0)', 'font-size': '12px' }, false, { 'font-size': '12px' }],
  ['글이 있는 요소는 물려받았어도 글자 크기와 색을 남긴다', { color: 'rgb(0, 0, 0)', 'font-size': '16px', 'font-weight': '400' }, true, { 'font-size': '16px', color: 'rgb(0, 0, 0)' }],
  ['네 변의 테두리가 같으면 하나로 적는다', { 'border-top': '1px solid red', 'border-right': '1px solid red', 'border-bottom': '1px solid red', 'border-left': '1px solid red' }, false, { border: '1px solid red' }],
  ['테두리가 한 변에만 있으면 그 변만 적는다', { 'border-top': '0px none red', 'border-right': '0px none red', 'border-bottom': '2px solid red', 'border-left': '0px none red' }, false, { 'border-bottom': '2px solid red' }],
  ['자리만 옮긴 transform 은 그 값만 적는다', { transform: 'matrix(1, 0, 0, 1, -6, -6)', width: '12px', height: '12px' }, false, { transform: 'matrix(1, 0, 0, 1, -6, -6)' }],
  ['제자리인 transform 은 적지 않는다', { transform: 'matrix(1, 0, 0, 1, 0, 0)', width: '12px', height: '12px' }, false, {}],
  ['돌리거나 늘린 요소는 rect 가 겉넓이이므로 원래 크기도 적는다', { transform: 'matrix(0, 1, -1, 0, 0, 0)', width: '40px', height: '10px' }, false, { transform: 'matrix(0, 1, -1, 0, 0, 0)', width: '40px', height: '10px' }],
], (own, hasText, want) => assert.deepEqual(visibleStyle(own, inherited, hasText), want)));

test('relativeRect', (t) => table(t, [
  ['프레임의 왼쪽 위를 기준으로 소수 첫째 자리까지 적는다', { x: 26.04, y: 42.26, width: 43.35, height: 24 }, { x: 10, y: 10 }, [16, 32.3, 43.4, 24]],
  ['0 에 가까운 음수도 0 이다', { x: 9.99, y: 10, width: 1, height: 1 }, { x: 10, y: 10 }, [0, 0, 1, 1]],
], (rect, origin, want) => assert.deepEqual(relativeRect(rect, origin), want)));

test('unionRect', (t) => table(t, [
  ['상자들을 모두 담는 가장 작은 상자다', [{ x: 0, y: 10, width: 10, height: 10 }, { x: 20, y: 0, width: 5, height: 5 }], { x: 0, y: 0, width: 25, height: 20 }],
  ['상자가 없으면 없다', [], null],
], (rects, want) => assert.deepEqual(unionRect(rects), want)));

test('nodeText', (t) => table(t, [
  ['줄바꿈과 이어진 공백은 하나로 줄인다', ' 오늘\n  노을 ', '오늘 노을'],
  ['200자를 넘으면 글자를 쪼개지 않고 자른다', '🔥'.repeat(201), '🔥'.repeat(200)],
], (text, want) => assert.equal(nodeText(text), want)));

test('animationPhase', (t) => table(t, [
  ['끝이 있는 애니메이션은 끝난 모습으로 잰다', { playState: 'running', endTime: 300 }, 'end'],
  ['되풀이하는 애니메이션은 없는 모습으로 잰다', { playState: 'running', endTime: Infinity }, 'none'],
  ['멈춘 애니메이션은 지금 보이는 모습으로 잰다', { playState: 'paused', endTime: 1000 }, 'now'],
  ['되풀이하다 멈춘 애니메이션도 지금 보이는 모습으로 잰다', { playState: 'paused', endTime: Infinity }, 'now'],
], (animation, want) => assert.equal(animationPhase(animation), want)));
