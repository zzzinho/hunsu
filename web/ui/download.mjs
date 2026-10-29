import { exportURL, filenameOf } from '../download.mjs';
import { request } from './api.mjs';
import { state } from './editor.mjs';
import { t } from './lang.mjs';
import { deviceWidth } from './render.mjs';
import { showStatus } from './status.mjs';

const menu = document.querySelector('#export');

async function download(kind) {
  menu.open = false;
  showStatus(t('export.running'));
  const res = await request(exportURL(kind, state.preview, deviceWidth));
  showStatus('');
  const link = document.createElement('a');
  link.href = URL.createObjectURL(await res.blob());
  link.download = filenameOf(res.headers.get('Content-Disposition') ?? '');
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

menu.ontoggle = () => {
  menu.querySelectorAll('[data-export][data-page]').forEach((button) => { button.disabled = !state.preview; });
};
menu.querySelectorAll('[data-export]').forEach((button) => {
  button.onclick = () => download(button.dataset.export);
});
document.addEventListener('click', (event) => {
  if (!event.target.closest('#export')) menu.open = false;
});
