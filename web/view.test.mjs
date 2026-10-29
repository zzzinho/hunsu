import { test } from 'node:test';
import assert from 'node:assert/strict';
import { followAction, listReaction, modeOf, openFile, pageFileName, pageFromPath, reactionTo, watchList } from './view.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const pageOpen = { open: 'a.html', preview: 'a.html' };
const designOpen = { open: 'DESIGN.md', preview: 'a.html' };

test('modeOf', (t) => table(t, [
  ['html 은 htmlmixed 모드로 연다', 'a.html', 'htmlmixed'],
  ['css 는 css 모드로 연다', 'design.css', 'css'],
  ['md 는 markdown 모드로 연다', 'DESIGN.md', 'markdown'],
  ['모르는 확장자는 일반 텍스트로 연다', 'notes.txt', null],
], (path, want) => assert.equal(modeOf(path), want)));

test('pageFromPath', (t) => table(t, [
  ['렌더 주소에서 페이지 파일 이름을 뽑는다', '/p/about.html', 'about.html'],
  ['인코딩된 이름은 풀어서 돌려준다', '/p/my%20page.html', 'my page.html'],
  ['페이지가 아닌 렌더 주소는 페이지로 보지 않는다', '/p/design.css', null],
  ['렌더 주소가 아니면 페이지로 보지 않는다', 'blank', null],
], (pathname, want) => assert.equal(pageFromPath(pathname), want)));

test('pageFileName', (t) => table(t, [
  ['이름에 .html 을 붙여 페이지 파일 이름을 만든다', 'about', 'about.html'],
  ['이미 .html 로 끝나면 그대로 둔다', 'about.html', 'about.html'],
  ['앞뒤 공백은 지운다', '  about ', 'about.html'],
], (name, want) => assert.equal(pageFileName(name), want)));

test('openFile', (t) => table(t, [
  ['페이지를 열면 렌더 화면도 그 페이지를 보여준다', { open: null, preview: null }, 'a.html', pageOpen],
  ['디자인 시스템 파일을 열면 렌더 화면은 보던 페이지를 유지한다', pageOpen, 'DESIGN.md', designOpen],
], (state, path, want) => assert.deepEqual(openFile(state, path), want)));

test('watchList', (t) => table(t, [
  ['열린 페이지와 design.css 를 감시한다', pageOpen, ['a.html', 'design.css']],
  ['디자인 시스템 파일을 열면 렌더 중인 페이지도 함께 감시한다', designOpen, ['DESIGN.md', 'a.html', 'design.css']],
  ['아무것도 열지 않았으면 design.css 만 감시한다', { open: null, preview: null }, ['design.css']],
], (state, want) => assert.deepEqual(watchList(state), want)));

test('reactionTo', (t) => table(t, [
  ['열린 페이지가 바뀌면 렌더 화면과 에디터를 새로고침한다', 'a.html', pageOpen, false, { preview: true, editor: true, conflict: false }],
  ['저장하지 않은 편집이 있으면 에디터는 덮어쓰지 않고 충돌을 확인한다', 'a.html', pageOpen, true, { preview: true, editor: false, conflict: true }],
  ['design.css 가 바뀌면 렌더 화면을 새로고침한다', 'design.css', pageOpen, false, { preview: true, editor: false, conflict: false }],
  ['렌더 중이 아닌 파일이 바뀌면 렌더 화면은 그대로 둔다', 'DESIGN.md', designOpen, false, { preview: false, editor: true, conflict: false }],
], (changed, state, dirty, want) => assert.deepEqual(reactionTo(changed, state, dirty), want)));

test('listReaction', (t) => table(t, [
  ['열린 파일과 렌더 중인 페이지가 남아 있으면 그대로 둔다', pageOpen, { pages: ['a.html'], files: ['a.html'] }, null],
  ['페이지가 없어도 열린 디자인 시스템 파일은 그대로 둔다', { open: 'DESIGN.md', preview: null }, { pages: [], files: ['DESIGN.md'] }, null],
  ['열린 파일이 사라지면 첫 페이지를 연다', pageOpen, { pages: ['b.html'], files: ['b.html'] }, ['open', 'b.html']],
  ['렌더 중인 페이지가 사라지면 첫 페이지를 연다', designOpen, { pages: ['b.html'], files: ['DESIGN.md', 'b.html'] }, ['open', 'b.html']],
  ['아무것도 열지 않았으면 첫 페이지를 연다', { open: null, preview: null }, { pages: ['a.html'], files: ['a.html'] }, ['open', 'a.html']],
  ['열 페이지가 없으면 모두 닫는다', pageOpen, { pages: [], files: [] }, ['close']],
], (state, list, want) => assert.deepEqual(listReaction(state, list), want)));

test('followAction', (t) => table(t, [
  ['렌더 화면이 링크로 다른 페이지에 가면 그 페이지를 연다', 'a.html', '/p/b.html', ['open', 'b.html']],
  ['렌더 화면이 디자인 밖으로 나가면 보던 페이지로 돌아온다', 'a.html', '/api/files', ['back']],
  ['보던 페이지를 다시 읽은 것이면 그대로 둔다', 'a.html', '/p/a.html', null],
  ['보던 페이지가 없으면 그대로 둔다', null, 'blank', null],
], (preview, pathname, want) => assert.deepEqual(followAction(preview, pathname), want)));
