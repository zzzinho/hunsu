import { test } from 'node:test';
import assert from 'node:assert/strict';
import { addressOf, frameOf, indexAddresses, isName, pathOf } from './address.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const el = (id, dataset, children = [], shadow = null) => ({ id, dataset, children, shadowRoot: shadow && { children: shadow } });
const chip = (dataset) => el('host', dataset, [], [el('chip', { node: 'chip' }, [el('emoji', { node: 'emoji' }), el('plain', {})])]);

test('indexAddresses', (t) => table(t, [
  ['프레임의 이름은 / 로 잇고 컴포넌트 안은 # 뒤에 노드 이름 하나만 적는다',
    [el('post', { i: 'post' }, [chip({ i: 'react-0' })], [el('info', { node: 'info' }, [el('caption', { node: 'caption' })])])],
    ['post<', 'post#info<post', 'post#caption<post#info', 'post/react-0<post', 'post/react-0#chip<post/react-0', 'post/react-0#emoji<post/react-0#chip'],
    { plain: 'post/react-0#chip', caption: 'post#caption' }],
  ['컴포넌트 안의 컴포넌트는 # 로 이어 붙인다',
    [el('post', { i: 'post' }, [], [el('badge', { node: 'badge' }, [], [el('label', { node: 'label' })])])],
    ['post<', 'post#badge<post', 'post#badge#label<post#badge'], { label: 'post#badge#label' }],
  ['이름 없는 요소는 이름 있는 가장 가까운 조상의 주소를 쓴다',
    [el('wrap', {}, [el('post', { i: 'post' }, [el('inner', {})])])], ['post<'], { wrap: '', post: 'post', inner: 'post' }],
  ['이름 없는 컴포넌트 안의 노드는 주소가 없고 바깥 조상의 주소를 쓴다',
    [el('post', { i: 'post' }, [chip({})])], ['post<'], { chip: 'post', emoji: 'post' }],
  ['주소가 될 수 없는 이름은 이름이 없는 것과 같다', [el('post', { i: 'my post' }, [el('inner', { i: 'a' })])], ['a<'], { post: '', inner: 'a' }],
  ['프레임의 data-node 와 컴포넌트 안의 data-i 는 이름이 아니다',
    [el('a', { node: 'x' }), el('b', { i: 'b' }, [], [el('c', { i: 'y' })])], ['b<'], { a: '', c: 'b' }],
  ['겹친 주소는 먼저 나온 요소의 것이다', [el('a', { i: 'post' }), el('b', { i: 'post' })], ['post<'], { a: 'post', b: 'post' }],
], (children, want, owners) => {
  const { entries, owner } = indexAddresses(el('frame', {}, children));
  assert.deepEqual(entries.map((e) => `${e.path}<${e.parent}`), want);
  const byId = Object.fromEntries([...owner].map(([e, path]) => [e.id, path]));
  assert.deepEqual(Object.fromEntries(Object.keys(owners).map((id) => [id, byId[id]])), owners);
}));

test('isName', (t) => table(t, [
  ['영문자, 숫자, 밑줄, 붙임표를 쓴다', 'React_chip-0', true],
  ['빈 이름은 안 된다', '', false],
  ['주소의 구분 글자는 안 된다', 'post/0', false],
  ['한글은 안 된다', '칩', false],
  ['65자는 안 된다', 'a'.repeat(65), false],
  ['없는 이름은 안 된다', undefined, false],
], (name, want) => assert.equal(isName(name), want)));

test('addressOf', (t) => table(t, [
  ['프레임 이름과 경로를 주소로 잇고 다시 나눈다', '02-extended', 'post/react-0#chip', '02-extended:post/react-0#chip'],
  ['프레임 자체는 경로가 비어 있다', '02-extended', '', '02-extended:'],
], (frame, path, want) => {
  assert.equal(addressOf(frame, path), want);
  assert.deepEqual([frameOf(want), pathOf(want)], [frame, path]);
}));
