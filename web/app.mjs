import { translatePage } from './i18n.mjs';
import { checkStatus, loadModels, showPlaceholder, showSendLabel } from './ui/chat.mjs';
import './ui/download.mjs';
import { openExisting } from './ui/editor.mjs';
import { refreshList } from './ui/files.mjs';
import './ui/keys.mjs';
import { setLanguage, t } from './ui/lang.mjs';
import { applyLayout } from './ui/layout.mjs';
import { showStatus, userAction } from './ui/status.mjs';
import './ui/versions.mjs';

const lang = document.querySelector('#lang');

function applyLanguage() {
  document.documentElement.lang = t.lang;
  translatePage(document, t);
  lang.value = t.lang;
  showPlaceholder();
  showSendLabel();
}

lang.onchange = userAction(async ({ target }) => {
  setLanguage(target.value);
  applyLanguage();
  await Promise.all([loadModels(), refreshList()]);
});
window.onunhandledrejection = ({ reason }) => showStatus(reason.message);

applyLanguage();
applyLayout();
await Promise.all([loadModels(), openExisting(), checkStatus()]);
