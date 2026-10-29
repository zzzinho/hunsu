import { translator } from '../i18n.mjs';
import { store, stored } from '../storage.mjs';

export let t = translator(stored('hunsu.lang', 'en'));

export function setLanguage(lang) {
  t = translator(lang);
  store('hunsu.lang', t.lang);
}
