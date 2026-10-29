import { timeText, versionLabel } from '../versions.mjs';
import { request } from './api.mjs';
import { addMessage, running } from './chat.mjs';
import { openExisting, save, state } from './editor.mjs';
import { t } from './lang.mjs';
import { userAction } from './status.mjs';

const $ = (selector) => document.querySelector(selector);
const dialog = $('#versions');
const note = $('#version-note');

function versionItem(version) {
  const item = document.createElement('li');
  const thumb = document.createElement(version.thumb ? 'img' : 'div');
  thumb.className = 'thumb';
  if (version.thumb) {
    thumb.src = `/api/versions/thumb?id=${version.id}`;
    thumb.alt = '';
    thumb.loading = 'lazy';
  } else {
    thumb.textContent = version.page || t('versions.noThumb');
  }
  const title = document.createElement('strong');
  title.textContent = `v${version.id} · ${versionLabel(version, t)}`;
  const meta = document.createElement('span');
  meta.className = 'meta';
  meta.textContent = [timeText(new Date(version.time), new Date(), t), version.page].filter(Boolean).join(' · ');
  const restore = document.createElement('button');
  restore.type = 'button';
  restore.textContent = t('versions.restore');
  restore.disabled = Boolean(running);
  restore.onclick = () => noteErrors(restoreVersion(version.id));
  item.append(thumb, title, meta, restore);
  return item;
}

function noteErrors(promise) {
  return promise.catch((error) => { note.textContent = error.message; });
}

async function showVersions() {
  note.textContent = '';
  const versions = await (await request('/api/versions')).json();
  $('#version-list').replaceChildren(...versions.map(versionItem));
  $('#version-save').disabled = Boolean(running);
}

async function restoreVersion(id) {
  await save();
  await request(`/api/versions/restore?id=${id}&page=${encodeURIComponent(state.preview ?? '')}`, { method: 'POST' });
  addMessage('progress', t('versions.restored', { id }));
  await Promise.all([showVersions(), openExisting()]);
  note.textContent = t('versions.restored', { id });
}

$('#versions-open').onclick = userAction(async () => {
  await showVersions();
  dialog.showModal();
});
$('#versions-close').onclick = () => dialog.close();
$('#version-save').onclick = () => noteErrors((async () => {
  await save();
  const res = await request(`/api/versions?page=${encodeURIComponent(state.preview ?? '')}`, { method: 'POST' });
  const { saved } = await res.json();
  await showVersions();
  note.textContent = saved ? t('versions.saved') : t('versions.same');
})());
