import { NEW_RUN, elapsedText, parseSSE, readEvent } from '../chat.mjs';
import { request } from './api.mjs';
import { open, openExisting, reportUI, save, setReadOnly, state } from './editor.mjs';
import { t } from './lang.mjs';
import { frameTools } from './render.mjs';
import { userAction } from './status.mjs';
import { showVariants } from './variants.mjs';

const $ = (selector) => document.querySelector(selector);
const promptForm = $('#prompt');
const promptInput = promptForm.elements.prompt;

export let running = null;
export let selection = null;

export function addMessage(role, text) {
  const item = document.createElement('li');
  item.className = role;
  item.textContent = text;
  $('#messages').append(item);
  item.scrollIntoView({ block: 'end' });
  return item;
}

function addProgress() {
  const item = addMessage('progress running', '');
  const step = document.createElement('span');
  const elapsed = document.createElement('span');
  step.setAttribute('aria-live', 'polite');
  step.textContent = t('step.sending');
  elapsed.className = 'elapsed';
  item.append(step, elapsed);
  const started = Date.now();
  const tick = () => { elapsed.textContent = elapsedText(Date.now() - started, t); };
  tick();
  const timer = setInterval(tick, 1000);
  return {
    show(text) { if (text) step.textContent = text; },
    finish(text) {
      clearInterval(timer);
      tick();
      item.classList.remove('running');
      this.show(text);
    },
  };
}

function setRunning(controller) {
  running = controller;
  const busy = Boolean(controller);
  setReadOnly(busy);
  promptInput.disabled = busy;
  promptForm.elements.variants.disabled = busy;
  $('#undo').disabled = busy;
  $('#new-chat').disabled = busy;
  showSendLabel();
}

export function showSendLabel() {
  $('#send').textContent = running ? t('cancel') : t('send');
}

async function* streamEvents(res) {
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
  let rest = '';
  for (let chunk = await reader.read(); !chunk.done; chunk = await reader.read()) {
    const parsed = parseSSE(rest + chunk.value);
    rest = parsed.rest;
    yield* parsed.events;
  }
}

async function sendPrompt(prompt) {
  setRunning(new AbortController());
  try {
    await save();
  } catch (error) {
    setRunning(null);
    throw error;
  }
  promptInput.value = '';
  const count = Number(promptForm.elements.variants.value);
  addMessage('user', count > 1 ? t('variants.request', { prompt, count }) : prompt);
  const progress = addProgress();
  let run = NEW_RUN;
  try {
    const res = await request(count > 1 ? '/api/chat/variants' : '/api/chat', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ prompt, page: state.preview ?? '', model: promptForm.elements.model.value, selection, count }),
      signal: running.signal,
    });
    for await (const event of streamEvents(res)) {
      const read = readEvent(run, event, t);
      run = read.run;
      if (read.reply) addMessage('assistant', read.reply);
      progress.show(read.step);
    }
    progress.finish();
  } catch (error) {
    progress.finish(error.name === 'AbortError' ? t('message.canceled') : t('message.error', { message: error.message }));
  } finally {
    setRunning(null);
    if (run.created) await open(run.created);
    else await openExisting();
  }
  if (count > 1 && run.ended) {
    const item = addMessage('progress', t('variants.made', { count }));
    const reopen = document.createElement('button');
    reopen.type = 'button';
    reopen.textContent = t('variants.show');
    reopen.onclick = userAction(showVariants);
    item.append(reopen);
    await showVariants();
  }
}

export function showSelection(next, picked) {
  selection = next;
  const chip = $('#selection');
  chip.hidden = !next;
  chip.querySelector('code').textContent = next?.selector ?? '';
  showPlaceholder();
  if (picked) promptInput.focus();
  reportUI();
}

export function showPlaceholder() {
  promptInput.placeholder = t(selection ? 'prompt.placeholderSelected' : 'prompt.placeholder');
}

const modelLabel = (model, isDefault) => [model.label, model.fast && t('model.fast'), isDefault && t('model.default')].filter(Boolean).join(' ');

export async function checkStatus() {
  const status = await (await request('/api/status')).json();
  if (!status.ready) addMessage('notice', t(`status.${status.problem}`, { provider: status.provider, fix: status.fix }));
}

export async function loadModels() {
  const models = await (await request('/api/models')).json();
  const select = promptForm.elements.model;
  const chosen = select.value;
  select.replaceChildren(...models.map((model, i) => new Option(modelLabel(model, i === 0), model.id)));
  if (models.some((model) => model.id === chosen)) select.value = chosen;
  select.hidden = models.length === 0;
}

$('#selection button').onclick = () => frameTools.clear();
promptForm.onsubmit = userAction((event) => {
  event.preventDefault();
  if (running) return running.abort();
  const prompt = promptInput.value.trim();
  if (!prompt) return;
  sendPrompt(prompt);
});
promptInput.onkeydown = (event) => {
  if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
    event.preventDefault();
    promptForm.requestSubmit();
  }
};
$('#undo').onclick = userAction(async () => {
  await request(`/api/undo?page=${encodeURIComponent(state.preview ?? '')}`, { method: 'POST' });
  addMessage('progress', t('message.undone'));
  await openExisting();
});
$('#new-chat').onclick = userAction(async () => {
  await request('/api/chat/reset', { method: 'POST' });
  $('#messages').replaceChildren();
  addMessage('progress', t('message.newChat'));
});
