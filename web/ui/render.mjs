import { store, stored } from '../storage.mjs';
import { replaceText } from '../textedit.mjs';
import { frameBox, zoomBy, zoomStep, zoomText } from '../zoom.mjs';
import { readFile, writeFile } from './api.mjs';
import { running, showSelection } from './chat.mjs';
import { save, state } from './editor.mjs';
import { createFrameTools } from './frame.mjs';
import { handleKey } from './keys.mjs';
import { t } from './lang.mjs';

const $ = (selector) => document.querySelector(selector);
const $$ = (selector) => document.querySelectorAll(selector);
const frame = $('#frame');
const frameBoxElement = $('.frame-box');
const stage = $('.stage');

export let zoom = stored('hunsu.zoom', 1);
export let deviceWidth = null;

export const frameTools = createFrameTools(frame, {
  onPick: showSelection,
  onKey: handleKey,
  onZoom: (deltaY) => setZoom(zoomBy(zoom, deltaY)),
  onEditText: (edit) => editText(edit),
  canEdit: () => !running,
});

function decodeHTML(raw) {
  const box = document.createElement('textarea');
  box.innerHTML = raw;
  return box.value;
}

async function editText(edit) {
  const page = state.preview;
  if (state.open === page) await save();
  const { text, tag } = await readFile(page);
  const next = replaceText(text, edit, decodeHTML);
  if (next === null) {
    frameTools.reload();
    throw new Error(t('textEdit.notFound'));
  }
  await writeFile(page, next, tag);
}

export function setTool(tool) {
  frameTools.setTool(tool);
  $$('[data-tool]').forEach((button) => button.setAttribute('aria-pressed', button.dataset.tool === tool));
}

function layoutFrame() {
  const padding = deviceWidth ? 48 : 0;
  const box = frameBox({ width: deviceWidth, zoom, stage: { width: stage.clientWidth, height: stage.clientHeight - padding } });
  Object.assign(frame.style, { width: `${box.width}px`, height: `${box.height}px`, transform: `scale(${zoom})` });
  Object.assign(frameBoxElement.style, { width: `${box.boxWidth}px`, height: `${box.boxHeight}px` });
  $('#zoom-level').textContent = zoomText(zoom);
}

export function setZoom(next) {
  zoom = next;
  layoutFrame();
  store('hunsu.zoom', zoom);
}

$$('[data-width]').forEach((button) => {
  button.onclick = () => {
    deviceWidth = Number(button.dataset.width) || null;
    stage.classList.toggle('device', Boolean(deviceWidth));
    $$('[data-width]').forEach((other) => other.setAttribute('aria-pressed', other === button));
    layoutFrame();
  };
});
$$('[data-zoom]').forEach((button) => {
  button.onclick = () => setZoom(zoomStep(zoom, Number(button.dataset.zoom)));
});
$('#zoom-level').onclick = () => setZoom(1);
stage.addEventListener('wheel', (event) => {
  if (!event.ctrlKey) return;
  event.preventDefault();
  setZoom(zoomBy(zoom, event.deltaY));
}, { passive: false });
new ResizeObserver(layoutFrame).observe(stage);
$$('[data-tool]').forEach((button) => {
  button.onclick = () => setTool(button.dataset.tool);
});
