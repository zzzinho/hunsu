import { followAction, listReaction, modeOf, openFile, reactionTo, watchList } from '../view.mjs';
import { createFile, readFile, writeFile } from './api.mjs';
import { selection } from './chat.mjs';
import { refreshList } from './files.mjs';
import { t } from './lang.mjs';
import { frameTools } from './render.mjs';
import { userAction } from './status.mjs';

const $ = (selector) => document.querySelector(selector);
const frame = $('#frame');
const openPath = $('#open-path');
const editor = CodeMirror($('#editor'), {
  theme: 'hunsu',
  lineNumbers: true,
  lineWrapping: true,
  // 끌어다 놓은 파일은 에셋으로 올린다. CodeMirror 가 내용을 편집기에 붙이지 않게 한다.
  allowDropFileTypes: [],
  extraKeys: { 'Cmd-S': userAction(save), 'Ctrl-S': userAction(save) },
});

export let state = { open: null, preview: null };
// 편집기 내용을 읽거나 저장한 때의 파일 태그. 저장할 때 그 뒤로 다른 곳에서 바뀌었는지 서버가 비교한다.
let editorTag = null;
let diskTag = null;
let events;

export async function open(path) {
  if (!editor.isClean() && !confirm(t('confirm.discard'))) return;
  const { text, tag } = await readFile(path);
  const previousPreview = state.preview;
  state = openFile(state, path);
  editor.setOption('mode', modeOf(path));
  editor.setValue(text);
  editor.clearHistory();
  editor.markClean();
  editorTag = tag;
  showConflict(null);
  showDirty();
  openPath.textContent = path;
  if (state.preview !== previousPreview) {
    frameTools.clear();
    frame.src = `/p/${encodeURIComponent(state.preview)}`;
  }
  watch();
  await refreshList();
}

export async function create(path) {
  await createFile(path);
  await open(path);
}

function closeAll() {
  if (!editor.isClean() && !confirm(t('confirm.discard'))) return;
  state = { open: null, preview: null };
  editor.setValue('');
  editor.clearHistory();
  editor.markClean();
  editorTag = null;
  showConflict(null);
  showDirty();
  openPath.textContent = '';
  frame.removeAttribute('src');
  watch();
  reportUI();
}

export function reportUI() {
  fetch('/api/ui', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ page: state.preview ?? '', selection }),
  }).catch(() => {});
}

export async function openExisting() {
  const list = await refreshList();
  const [action, path] = listReaction(state, list) ?? [];
  if (action === 'open') await open(path);
  if (action === 'close') closeAll();
}

async function followFrame() {
  let pathname = '';
  try {
    pathname = frame.contentWindow.location.pathname;
  } catch {}
  const [action, page] = followAction(state.preview, pathname) ?? [];
  if (action === 'open') await open(page).catch(() => {});
  // 열지 못했으면(편집을 버리지 않기로 했거나 읽기 실패) 보던 페이지로 돌아온다.
  if (action && state.preview !== page) frame.src = `/p/${encodeURIComponent(state.preview)}`;
}

// 바뀐 것이 없으면 쓰지 않는다. LLM 이나 외부 에디터가 방금 쓴 내용을 다시 읽기 전 내용으로 덮어쓰지 않게.
export async function save() {
  const path = state.open;
  if (!path || editor.isClean()) return;
  const text = editor.getValue();
  let tag;
  try {
    tag = await writeFile(path, text, editorTag);
  } catch (error) {
    if (error.status === 412) await syncEditor(path);
    throw error;
  }
  if (path !== state.open) return;
  editorTag = tag;
  // 저장하는 사이 더 친 글은 저장하지 않은 것으로 남긴다.
  if (editor.getValue() === text) editor.markClean();
  showDirty();
  showConflict(null);
}

// 다시 읽는 사이 다른 파일을 열었으면 버린다. 편집기에 저장하지 않은 내용이 있는데 다른 곳에서 파일이 바뀌었으면 어느 쪽을 남길지 고르게 한다.
async function syncEditor(path, { discardEdits = false } = {}) {
  const { text, tag } = await readFile(path);
  const reaction = reactionTo(path, state, !discardEdits && !editor.isClean());
  if (reaction.editor) replaceEditor(text, tag);
  else if (reaction.conflict && tag !== editorTag) showConflict(tag);
}

function showConflict(tag) {
  diskTag = tag;
  $('#conflict').hidden = !tag;
}

function replaceEditor(text, tag) {
  editorTag = tag;
  showConflict(null);
  if (text !== editor.getValue()) {
    const cursor = editor.getCursor();
    editor.setValue(text);
    editor.setCursor(cursor);
  }
  editor.markClean();
  showDirty();
}

function watch() {
  events?.close();
  const query = new URLSearchParams(watchList(state).map((path) => ['path', path]));
  events = new EventSource(`/api/events?${query}`);
  events.onopen = reportUI;
  events.addEventListener('change', ({ data: changed }) => {
    const reaction = reactionTo(changed, state, !editor.isClean());
    if (reaction.preview && state.preview) frameTools.reload();
    if (reaction.editor || reaction.conflict) syncEditor(changed).catch(() => {});
  });
  events.addEventListener('list', () => openExisting().catch(() => {}));
  events.addEventListener('command', ({ data }) => {
    const command = JSON.parse(data);
    if (command.kind === 'open') open(command.page);
  });
}

function showDirty() {
  openPath.dataset.dirty = !editor.isClean();
}

export function setReadOnly(readOnly) {
  editor.setOption('readOnly', readOnly);
}

export function refreshEditor() {
  editor.refresh();
}

editor.on('change', showDirty);
frame.addEventListener('load', () => followFrame());
$('#save').onclick = userAction(save);
$('#conflict-reload').onclick = userAction(() => syncEditor(state.open, { discardEdits: true }));
$('#conflict-overwrite').onclick = userAction(() => {
  editorTag = diskTag;
  return save();
});
