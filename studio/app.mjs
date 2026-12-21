// 프로젝트 폴더를 읽어 프레임 격자를 실제 DOM 으로 그린다. 판단은 runtime.mjs 에 있다.
import { canvasScale, frameInfo, parseMeta, propStyles, scopeTokens, undefinedTags } from './runtime.mjs';

const $ = (s) => document.querySelector(s);
const canvas = $('#canvas');

const problems = [];
function report(message) {
  problems.push(message);
  const list = $('#problems');
  list.hidden = false;
  list.replaceChildren(...problems.map((p) => Object.assign(document.createElement('li'), { textContent: p })));
}

async function read(path) {
  const r = await fetch(path);
  if (!r.ok) throw new Error(`${path}: ${r.status} ${(await r.text()).trim()}`);
  return r;
}
const projectText = async (path) => (await read('/project/' + path)).text();

// ── 컴포넌트 ──

const BASE_CSS = '*, *::before, *::after { box-sizing: border-box; }\n';
const components = new Map();

function parseComponent(src) {
  const doc = new DOMParser().parseFromString(src, 'text/html');
  const template = doc.querySelector('template');
  if (!template) throw new Error('<template> 이 없다');
  return {
    meta: parseMeta(doc.querySelector('script[data-meta]')?.textContent ?? null),
    template: template.content,
    css: BASE_CSS + (doc.querySelector('style')?.textContent ?? ''),
  };
}

class Instance extends HTMLElement {
  connectedCallback() {
    if (this.shadowRoot) return;
    const def = components.get(this.localName);
    const root = this.attachShadow({ mode: 'open' });
    root.append(Object.assign(document.createElement('style'), { textContent: def.css }), document.importNode(def.template, true));
    const attrs = Object.fromEntries([...this.attributes].map((a) => [a.name, a.value]));
    for (const [name, value] of Object.entries(propStyles(def.meta.props, attrs))) {
      if (value == null) this.style.removeProperty(name);
      else this.style.setProperty(name, value);
    }
    for (const node of root.querySelectorAll('[data-bind]')) {
      const value = this.getAttribute(node.dataset.bind);
      if (value != null) node.textContent = value;
    }
  }
}

function defineComponent(name, src) {
  components.set(name, parseComponent(src));
  customElements.define(name, class extends Instance {});
}

// ── 프레임 ──

customElements.define('hunsu-frame', class extends HTMLElement {
  connectedCallback() {
    this.style.width = this.getAttribute('width') + 'px';
    this.style.height = this.getAttribute('height') + 'px';
  }
});

// all: initial 로 도구 화면의 글꼴·색이 프레임으로 상속되지 않게 끊는다.
const FRAME_CSS = `
:host { all: initial; display: block; }
${BASE_CSS}
hunsu-frame { display: flex; flex-direction: column; position: relative; overflow: hidden; background: #fff; }
:not(:defined) { display: block; min-height: 24px; outline: 2px dashed #d1242f; outline-offset: -2px; }
`;

function frameCard(name, src, tokens) {
  const card = Object.assign(document.createElement('section'), { className: 'frame-card' });
  const title = Object.assign(document.createElement('h2'), { className: 'frame-title', textContent: name });
  card.append(title);
  const frame = new DOMParser().parseFromString(src, 'text/html').querySelector('hunsu-frame');
  if (!frame) throw new Error('<hunsu-frame> 이 없다');
  const info = frameInfo({ name: frame.getAttribute('name'), width: frame.getAttribute('width'), height: frame.getAttribute('height') }, name);
  title.textContent = info.label;
  card.style.setProperty('--w', info.width);
  const body = Object.assign(document.createElement('div'), { className: 'frame-body' });
  const root = body.attachShadow({ mode: 'open' });
  root.append(Object.assign(document.createElement('style'), { textContent: FRAME_CSS + scopeTokens(tokens) }), document.importNode(frame, true));
  card.append(body);
  return { card, root, width: info.width };
}

function errorCard(label, error) {
  const card = Object.assign(document.createElement('section'), { className: 'frame-card' });
  card.append(
    Object.assign(document.createElement('h2'), { className: 'frame-title', textContent: label }),
    Object.assign(document.createElement('p'), { className: 'frame-error', textContent: error.message }),
  );
  return card;
}

// ── 캔버스 ──

let widths = [];
function fit() {
  const style = getComputedStyle(canvas);
  const available = canvas.clientWidth - 2 * parseFloat(style.getPropertyValue('--pad'));
  canvas.style.setProperty('--scale', canvasScale(widths, parseFloat(style.getPropertyValue('--gap')), available));
}
new ResizeObserver(fit).observe(canvas);

async function load() {
  const index = await (await read('/api/index')).json();
  const settle = (names, path) => Promise.allSettled(names.map((n) => projectText(path(n))));
  const [tokens, componentSrcs, frameSrcs] = await Promise.all([
    index.tokens ? projectText('tokens.css').catch((e) => (report(e.message), '')) : '',
    settle(index.components, (n) => `components/${n}.html`),
    settle(index.frames, (n) => `frames/${n}.html`),
  ]);

  index.components.forEach((name, i) => {
    const r = componentSrcs[i];
    try {
      if (r.status === 'rejected') throw r.reason;
      defineComponent(name, r.value);
    } catch (e) {
      report(`components/${name}.html: ${e.message}`);
    }
  });

  widths = [];
  canvas.replaceChildren();
  index.frames.forEach((name, i) => {
    const r = frameSrcs[i];
    try {
      if (r.status === 'rejected') throw r.reason;
      const { card, root, width } = frameCard(name, r.value, tokens);
      canvas.append(card);
      widths.push(width);
      const missing = undefinedTags([...root.querySelectorAll('*')].map((el) => el.localName), (tag) => !!customElements.get(tag));
      if (missing.length) report(`frames/${name}.html: 정의되지 않은 컴포넌트 ${missing.map((t) => `<${t}>`).join(', ')}`);
    } catch (e) {
      canvas.append(errorCard(`frames/${name}.html`, e));
      report(`frames/${name}.html: ${e.message}`);
    }
  });
  fit();
  $('#status').textContent = `프레임 ${index.frames.length}개 · 컴포넌트 ${index.components.length}개`;
  if (index.frames.length === 0) $('#status').textContent += ' · frames/ 에 프레임이 없다';
}

load().catch((e) => {
  $('#status').textContent = '불러오지 못했다';
  report(e.message);
});
