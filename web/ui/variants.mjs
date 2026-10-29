import { request } from './api.mjs';
import { addMessage } from './chat.mjs';
import { open, save, state } from './editor.mjs';
import { t } from './lang.mjs';
import { deviceWidth } from './render.mjs';
import { showStatus } from './status.mjs';

const $ = (selector) => document.querySelector(selector);
const dialog = $('#variants-dialog');

function variantColumn(variant) {
  const item = document.createElement('li');
  const title = document.createElement('strong');
  title.textContent = t('variants.take', { id: variant.id });
  const reply = document.createElement('p');
  reply.className = variant.error ? 'reply error' : 'reply';
  reply.textContent = variant.error || variant.reply;
  item.append(title, reply);
  if (!variant.error) {
    const shot = document.createElement('div');
    shot.className = 'shot';
    const preview = document.createElement('iframe');
    preview.title = t('variants.preview', { id: variant.id });
    preview.src = `/variant/${variant.id}/${encodeURIComponent(variant.page)}`;
    shot.append(preview);
    item.append(shot);
  }
  const choose = document.createElement('button');
  choose.type = 'button';
  choose.className = 'primary';
  choose.textContent = t('variants.pick');
  choose.disabled = Boolean(variant.error);
  choose.onclick = () => noteErrors(chooseVariant(variant));
  item.append(choose);
  return item;
}

function noteErrors(promise) {
  return promise.catch((error) => { $('#variant-note').textContent = error.message; });
}

// 미리보기는 보고 있는 너비로 렌더하고, 칸 너비에 맞게 줄여 보인다.
function fitVariantFrames() {
  const width = deviceWidth ?? 1280;
  document.querySelectorAll('#variant-list iframe').forEach((preview) => {
    const shot = preview.parentElement;
    const zoom = shot.clientWidth / width;
    Object.assign(preview.style, { width: `${width}px`, height: `${shot.clientHeight / zoom}px`, zoom });
  });
}

export async function showVariants() {
  const variants = await (await request('/api/variants')).json();
  if (!variants.length) {
    showStatus(t('variants.none'));
    return;
  }
  $('#variant-note').textContent = '';
  $('#variant-list').replaceChildren(...variants.map(variantColumn));
  dialog.showModal();
  fitVariantFrames();
}

async function chooseVariant(variant) {
  await save();
  await request(`/api/variants/choose?id=${variant.id}&page=${encodeURIComponent(state.preview ?? '')}`, { method: 'POST' });
  dialog.close();
  addMessage('progress', t('variants.picked', { id: variant.id }));
  await open(variant.page);
}

$('#variants-close').onclick = () => dialog.close();
$('#variants-discard').onclick = () => noteErrors((async () => {
  await request('/api/variants/discard', { method: 'POST' });
  dialog.close();
  addMessage('progress', t('variants.discarded'));
})());
