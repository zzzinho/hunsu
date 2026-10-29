import { DEFAULT_SIZES, keyDelta, resize, togglePanel } from '../layout.mjs';
import { store, stored } from '../storage.mjs';
import { refreshEditor } from './editor.mjs';

const $$ = (selector) => document.querySelectorAll(selector);
let panels = stored('hunsu.panels', { files: true, source: true });
let sizes = stored('hunsu.sizes', DEFAULT_SIZES);

export function applyLayout() {
  document.body.classList.toggle('files-hidden', !panels.files);
  document.body.classList.toggle('source-hidden', !panels.source);
  for (const [kind, size] of Object.entries(sizes)) document.documentElement.style.setProperty(`--${kind}-size`, `${size}px`);
  $$('[data-panel]').forEach((button) => {
    const which = button.dataset.panel;
    button.setAttribute('aria-pressed', which === 'focus' ? !panels.files && !panels.source : panels[which]);
  });
  $$('[data-resize]').forEach((handle) => handle.setAttribute('aria-valuenow', sizes[handle.dataset.resize]));
  if (panels.source) refreshEditor();
  store('hunsu.panels', panels);
  store('hunsu.sizes', sizes);
}

export function switchPanel(which) {
  panels = togglePanel(panels, which);
  applyLayout();
}

function connectResizer(handle) {
  const kind = handle.dataset.resize;
  const axis = handle.getAttribute('aria-orientation') === 'vertical' ? 'x' : 'y';
  const coordinate = (event) => (axis === 'x' ? event.clientX : event.clientY);
  const layoutNow = () => ({ sizes, panels, viewport: { width: innerWidth, height: document.querySelector('.source').clientHeight } });
  const update = (next) => {
    sizes = next;
    applyLayout();
  };
  handle.onpointerdown = (event) => {
    event.preventDefault();
    handle.setPointerCapture(event.pointerId);
    const origin = coordinate(event);
    const start = sizes[kind];
    document.body.classList.add('resizing', `resizing-${axis}`);
    handle.onpointermove = (move) => update(resize(layoutNow(), kind, start, coordinate(move) - origin));
  };
  handle.onlostpointercapture = () => {
    handle.onpointermove = null;
    document.body.classList.remove('resizing', `resizing-${axis}`);
  };
  handle.ondblclick = () => update({ ...sizes, [kind]: DEFAULT_SIZES[kind] });
  handle.onkeydown = (event) => {
    const delta = keyDelta(event.key, axis);
    if (!delta) return;
    event.preventDefault();
    update(resize(layoutNow(), kind, sizes[kind], delta));
  };
}

$$('[data-panel]').forEach((button) => {
  button.onclick = () => switchPanel(button.dataset.panel);
});
$$('[data-resize]').forEach(connectResizer);
