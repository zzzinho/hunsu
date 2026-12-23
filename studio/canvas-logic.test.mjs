import { test } from 'node:test';
import assert from 'node:assert/strict';
import { canvasScale, distinctProblems, frameInfo, framesToReport, oneAtATime } from './canvas-logic.mjs';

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
  ['너비가 0 이면 거부한다', { name: '홈', width: '0', height: '100' }, 'home', /width·height 는 유한한 양수여야 한다/],
  ['높이가 음수면 거부한다', { name: '홈', width: '100', height: '-1' }, 'home', /width·height 는 유한한 양수여야 한다/],
  ['무한대 크기는 거부한다', { name: '홈', width: 'Infinity', height: '100' }, 'home', /width·height 는 유한한 양수여야 한다/],
], (attrs, file, want) => {
  if (want instanceof RegExp) assert.throws(() => frameInfo(attrs, file), want);
  else assert.deepEqual(frameInfo(attrs, file), want);
}));

test('distinctProblems', (t) => {
  const [broken, thrown] = [{ file: 'components/post-card.html', message: '<template> 이 없다' }, { file: 'frames/a.html', message: '예외' }];
  return table(t, [
    ['여러 프레임이 같은 컴포넌트 문제를 알려도 하나로 합친다', [broken, thrown, { ...broken }], [broken, thrown]],
    ['같은 설명이라도 파일이 다르면 다른 문제다', [thrown, { ...thrown, file: 'frames/b.html' }], [thrown, { ...thrown, file: 'frames/b.html' }]],
    ['문제가 없으면 빈 목록이다', [], []],
    ['브라우저가 막은 자원은 형식 검사가 찾은 주소와 같으면 다시 알리지 않는다',
      [{ ...broken, blocks: 'HTTPS://x.test/a.png#i' }, { ...thrown, blocked: 'https://x.test/a.png' }], [broken]],
    ['상대 주소도 풀어서 견준다', [{ ...broken, blocks: '/a.mp4' }, { ...thrown, blocked: 'http://hunsu.test/a.mp4' }], [broken]],
    ['브라우저가 줄여 알리는 data: 와 inline 도 같은 일로 본다',
      [{ ...broken, blocks: 'data:text/css,b' }, { ...thrown, blocked: 'data' }, { ...broken, blocks: 'inline:' }, { ...thrown, blocked: 'inline' }], [broken]],
    ['형식 검사가 찾지 못한 것은 브라우저가 막은 대로 알린다', [{ ...broken, blocks: 'https://x.test/a.png' }, { ...thrown, blocked: 'https://x.test/b.png' }], [broken, thrown]],
  ], (problems, want) => assert.deepEqual(distinctProblems(problems, 'http://hunsu.test/'), want));
});

test('framesToReport', (t) => table(t, [
  ['바로 앞의 판에서 왔으면 다시 그린 프레임만 알린다', { from: 3, to: 4 }, ['a']],
  ['사이의 판을 건너뛰었으면 다시 그리지 않은 프레임도 알린다', { from: 3, to: 5 }, ['a', 'b']],
  ['같은 판을 다시 읽었으면 모두 알린다', { from: 3, to: 3 }, ['a', 'b']],
  ['처음 그렸으면 모두 알린다', { from: null, to: 1 }, ['a', 'b']],
], (seqs, want) => assert.deepEqual(framesToReport(seqs, ['a'], ['a', 'b']), want)));

test('oneAtATime', (t) => table(t, [
  ['한 번 부르면 한 번 한다', 1, ['v1']],
  ['하는 동안 여러 번 바뀌어도 마지막 판으로 끝난다', 5, ['v1', 'v5']],
], async (requests, want) => {
  let version = 0;
  const done = [];
  const request = oneAtATime(async () => {
    const read = version;
    await new Promise((resolve) => setImmediate(resolve));
    done.push(`v${read}`);
  });
  const all = Array.from({ length: requests }, () => { version += 1; return request(); });
  await Promise.all(all);
  assert.deepEqual(done, want);
}));
