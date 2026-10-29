import { keyAction } from '../keys.mjs';
import { switchPanel } from './layout.mjs';
import { frameTools, setTool, setZoom, zoom } from './render.mjs';

const promptInput = document.querySelector('#prompt').elements.prompt;
const isTyping = (target) => Boolean(target?.closest?.('input, textarea, select, [contenteditable], .CodeMirror'));
const keyHandlers = { zoom: setZoom, panel: switchPanel, tool: setTool, clear: () => frameTools.clear() };

export function handleKey(event) {
  const action = keyAction(event, {
    zoom,
    typing: isTyping(event.target),
    prompt: event.target === promptInput,
    dialog: Boolean(event.target?.closest?.('dialog')),
  });
  if (!action) return;
  event.preventDefault();
  const [name, value] = action;
  keyHandlers[name](value);
}

document.addEventListener('keydown', handleKey);
