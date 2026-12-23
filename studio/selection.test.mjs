import { test } from 'node:test';
import assert from 'node:assert/strict';
import { SharedSelection, isGone } from './selection.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

// 화면 하나에 차례로 일어난 일. sends 는 보낼 것을 꺼내 보내기 시작한 것이고, answered 와 rejected 는 그 답이다.
const pick = (address) => (s) => s.pick(address);
const gone = (s) => s.gone();
const hear = (address, reconnected = false) => (s) => s.hear(address, reconnected);
const sends = (s, sent) => sent.push(s.next());
const answered = (s, sent) => s.answered(sent.at(-1));
const rejected = (s, sent) => s.rejected(sent.at(-1));

test('SharedSelection', (t) => table(t, [
  ['열면 서버의 선택을 따르고 되돌려 보내지 않는다', [hear('a'), sends], 'a', [null]],
  ['다른 화면이 고르거나 푼 것을 따른다', [hear('a'), hear('b'), hear('')], '', []],
  ['고른 것은 바로 보이고 한 번 보낸다', [pick('a'), sends, answered, sends], 'a', [{ address: 'a' }, null]],
  ['보낸 것이 닿기 전에 받은 선택은 무시한다', [pick('a'), sends, hear('b')], 'a', [{ address: 'a' }]],
  ['보내기 전에 받은 선택은 내 것이 닿으면 옛것이다', [pick('a'), hear('b'), sends, answered], 'a', [{ address: 'a' }]],
  ['내 것이 닿은 뒤 다른 화면이 고른 것이 답보다 먼저 와도 따른다', [pick('a'), sends, hear('a'), hear('b'), answered], 'b', [{ address: 'a' }]],
  ['보내는 동안 또 고르면 마지막 것까지 보낸다', [pick('a'), sends, pick('b'), answered, sends, answered], 'b', [{ address: 'a' }, { address: 'b' }]],
  ['닿지 않은 것은 다시 보낸다', [pick('a'), sends, hear('b', true), sends], 'a', [{ address: 'a' }, { address: 'a' }]],
  ['서버가 거부하면 서버의 선택으로 돌아간다', [hear('b'), pick('a'), sends, rejected], 'b', [{ address: 'a' }]],

  ['요소가 사라지면 서버의 선택이 그것일 때만 풀게 한다', [hear('a'), gone, sends], '', [{ address: '', was: 'a' }]],
  ['사라진 것을 푸는 사이 다른 화면이 고른 것을 따른다', [hear('a'), gone, hear('b'), sends, answered], 'b', [{ address: '', was: 'a' }]],
  ['고른 것을 보내기 전에 사라지면 서버의 것을 푼다', [hear('b'), pick('a'), gone, sends], '', [{ address: '' }]],

  ['다시 이었는데 서버의 선택이 비었으면 내 것을 되살린다', [hear('a'), hear('', true), sends], 'a', [{ address: 'a', was: '' }]],
  ['다시 이었을 때 서버에 선택이 있으면 그것을 따른다', [hear('a'), hear('b', true), sends], 'b', [null]],
], (events, want, requests) => {
  const selection = new SharedSelection();
  const sent = [];
  events.forEach((event) => event(selection, sent));
  assert.deepEqual([selection.address, sent], [want, requests]);
}));

test('isGone', (t) => {
  const drawn = { drawn: true, nodes: [{ path: 'post' }] };
  return table(t, [
    ['그린 프레임에 있는 요소는 있다', 'home:post', drawn, false],
    ['프레임 자체는 있다', 'home:', drawn, false],
    ['그린 프레임에 없는 요소는 사라졌다', 'home:chip', drawn, true],
    ['프레임이 없어지면 사라졌다', 'home:post', undefined, true],
    ['그리지 못한 프레임의 요소는 사라졌는지 모른다', 'home:chip', { drawn: false, nodes: [] }, false],
  ], (address, view, want) => assert.equal(isGone(address, view), want));
});
