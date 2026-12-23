import { test } from 'node:test';
import assert from 'node:assert/strict';
import { changeRows, selectionDetail } from './panel-logic.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const project = {
  components: new Map([['post-card', '<b></b>'], ['x-chip', '<i></i>']]),
  frames: new Map([['home', '<post-card><x-chip></x-chip></post-card>'], ['about', '<x-chip></x-chip>'], ['empty', '<div></div>']]),
};
const nodes = [
  { path: 'post', parent: '', component: 'post-card', rect: [0, 32, 393, 713] },
  { path: 'post#info', parent: 'post', rect: [0, 600, 393, 96] },
  { path: 'post#caption', parent: 'post#info', rect: [16, 708, 361, 19], text: '노을', style: { 'font-size': '16px' } },
  { path: 'post/react-0', parent: 'post', component: 'x-chip', rect: [16, 655, 43, 24] },
  { path: 'post/react-0#chip', parent: 'post/react-0', rect: [16, 655, 43, 24] },
  { path: 'note', parent: '', hidden: true },
];
const detail = (path, over) => ({
  address: `home:${path}`, frameFile: 'frames/home.html', component: null, rect: null, text: '', style: [], ...over,
});
const root = { label: '프레임', path: '' };

test('selectionDetail', (t) => table(t, [
  ['컴포넌트 안의 요소는 부모까지의 걸음과 그것을 그린 컴포넌트, 쓰는 프레임을 보인다', 'post/react-0#chip', detail('post/react-0#chip', {
    crumbs: [root, { label: 'post', path: 'post' }, { label: 'react-0', path: 'post/react-0' }, { label: 'chip', path: 'post/react-0#chip' }],
    component: { name: 'x-chip', file: 'components/x-chip.html', frames: ['home', 'about'] }, rect: [16, 655, 43, 24],
  })],
  ['주소에 없는 컴포넌트 안의 부모도 걸음에 넣는다', 'post#caption', detail('post#caption', {
    crumbs: [root, { label: 'post', path: 'post' }, { label: 'info', path: 'post#info' }, { label: 'caption', path: 'post#caption' }],
    component: { name: 'post-card', file: 'components/post-card.html', frames: ['home'] }, rect: [16, 708, 361, 19], text: '노을', style: [['font-size', '16px']],
  })],
  ['프레임 자체는 프레임의 크기와 파일을 보인다', '', detail('', { crumbs: [root], rect: [0, 0, 393, 852] })],
  ['컴포넌트 밖의 보이지 않는 요소는 크기가 없다', 'note', detail('note', { crumbs: [root, { label: 'note', path: 'note' }] })],
  ['없는 요소는 보일 것이 없다', 'gone', null],
], (path, want) => assert.deepEqual(selectionDetail(`home:${path}`, { nodes, info: { width: 393, height: 852 } }, project), want)));

test('changeRows', (t) => {
  const change = (seq, by, undoes = 0) => ({ seq, note: `${seq}번`, by, files: ['a.html'], undoes });
  const row = (seq, who, undoable) => ({ seq, note: `${seq}번`, files: 'a.html', who, undoable });
  return table(t, [
    ['지금 되돌릴 수 있는 것 하나에만 되돌리기를 둔다', { changes: [change(2, 'agent'), change(1, 'agent')], undoable: 2 }, [row(2, '에이전트', true), row(1, '에이전트', false)]],
    ['되돌린 것은 누가 몇 번을 되돌렸는지 보인다', { changes: [change(3, 'user', 2)], undoable: 1 }, [row(3, '사용자 · 2번을 되돌림', false)]],
    ['되돌릴 것이 없으면 되돌리기가 없다', { changes: [change(1, 'agent')], undoable: 0 }, [row(1, '에이전트', false)]],
  ], (changes, want) => assert.deepEqual(changeRows(changes), want));
});
