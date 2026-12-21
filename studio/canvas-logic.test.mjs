import { test } from 'node:test';
import assert from 'node:assert/strict';
import { canvasScale, frameInfo, problemLines } from './canvas-logic.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

test('canvasScale', (t) => table(t, [
  ['프레임이 화면보다 좁으면 그대로 그린다', [393, 360], 32, 2000, 1],
  ['프레임 줄이 화면보다 넓으면 한 줄에 들어오게 줄인다', [400, 400, 400, 400], 32, 896, 0.5],
  ['아주 좁은 화면에서도 절반보다 작게 줄이지 않고 줄을 바꾼다', [400, 400, 400, 400], 32, 400, 0.5],
  ['프레임이 없으면 배율은 1 이다', [], 32, 800, 1],
], (widths, gap, available, want) => assert.equal(canvasScale(widths, gap, available), want)));

test('frameInfo', (t) => table(t, [
  ['프레임의 이름과 크기를 읽는다', { name: '홈', width: '393', height: '852' }, 'home', { label: '홈 · 393×852', width: 393, height: 852 }],
  ['이름이 없으면 파일 이름을 쓴다', { width: '360', height: '800' }, 'home', { label: 'home · 360×800', width: 360, height: 800 }],
  ['크기가 숫자가 아니면 이유와 함께 거부한다', { name: '홈', width: 'wide', height: '852' }, 'home', /width·height 는 유한한 양수여야 한다/],
  ['크기가 없으면 거부한다', { name: '홈' }, 'home', /width·height 는 유한한 양수여야 한다/],
  ['무한대 크기는 거부한다', { name: '홈', width: 'Infinity', height: '100' }, 'home', /width·height 는 유한한 양수여야 한다/],
], (attrs, file, want) => {
  if (want instanceof RegExp) assert.throws(() => frameInfo(attrs, file), want);
  else assert.deepEqual(frameInfo(attrs, file), want);
}));

test('problemLines', (t) => table(t, [
  ['문제를 파일 경로와 함께 한 줄씩 보인다', [{ file: 'frames/home.html', message: '정의되지 않은 컴포넌트 <x-y>' }], ['frames/home.html: 정의되지 않은 컴포넌트 <x-y>']],
  ['여러 프레임이 같은 컴포넌트 문제를 알려도 한 번만 보인다', [
    { file: 'components/post-card.html', message: '<template> 이 없다' },
    { file: 'frames/a.html', message: '예외' },
    { file: 'components/post-card.html', message: '<template> 이 없다' },
  ], ['components/post-card.html: <template> 이 없다', 'frames/a.html: 예외']],
  ['문제가 없으면 빈 목록이다', [], []],
], (problems, want) => assert.deepEqual(problemLines(problems), want)));
