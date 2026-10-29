import { pageFileName } from '../view.mjs';
import { request } from './api.mjs';
import { create, open, state } from './editor.mjs';
import { t } from './lang.mjs';
import { frameTools } from './render.mjs';
import { userAction } from './status.mjs';

const $ = (selector) => document.querySelector(selector);
const frame = $('#frame');

function fileButton(path, onClick, missing = false) {
  const button = document.createElement('button');
  button.textContent = missing ? `${path} ${t('files.create')}` : path;
  button.classList.toggle('missing', missing);
  button.setAttribute('aria-current', path === state.open);
  button.onclick = userAction(onClick);
  const item = document.createElement('li');
  item.append(button);
  return item;
}

export async function refreshList() {
  const { designSystem, pages, assets } = await (await request('/api/files')).json();
  $('#design-system').replaceChildren(...designSystem.map(({ path, exists }) =>
    fileButton(path, () => (exists ? open(path) : create(path)), !exists)));
  $('#pages').replaceChildren(...pages.map((path) => fileButton(path, () => open(path))));
  $('#assets').replaceChildren(...assets.map(assetLink));
  return { pages, files: [...designSystem.filter((e) => e.exists).map((e) => e.path), ...pages] };
}

function assetLink(path) {
  const link = document.createElement('a');
  link.href = `/p/${path.split('/').map(encodeURIComponent).join('/')}`;
  link.target = '_blank';
  link.textContent = path.slice(path.indexOf('/') + 1);
  const item = document.createElement('li');
  item.append(link);
  return item;
}

async function upload(files) {
  const results = await Promise.allSettled([...files].map((file) =>
    request(`/api/assets?name=${encodeURIComponent(file.name)}`, { method: 'POST', body: file })
      .catch((error) => { throw new Error(`${file.name}: ${error.message}`); })));
  await refreshList();
  if (state.preview) frameTools.reload();
  const failed = results.find((result) => result.status === 'rejected');
  if (failed) throw failed.reason;
}

const draggingFiles = (event) => event.dataTransfer?.types.includes('Files');

function acceptFileDrop(target) {
  target.addEventListener('dragover', (event) => {
    if (draggingFiles(event)) event.preventDefault();
  });
  target.addEventListener('drop', (event) => {
    if (!draggingFiles(event)) return;
    event.preventDefault();
    userAction(upload)(event.dataTransfer.files);
  });
}

acceptFileDrop(document);
frame.addEventListener('load', () => {
  if (frame.contentDocument) acceptFileDrop(frame.contentDocument);
});
$('.upload input').onchange = userAction(async ({ target }) => {
  try {
    await upload(target.files);
  } finally {
    target.value = '';
  }
});
$('#new-page').onsubmit = userAction(async (event) => {
  event.preventDefault();
  const input = event.target.elements.name;
  await create(pageFileName(input.value));
  input.value = '';
});
