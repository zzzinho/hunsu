// 프레임 하나를 그리는 렌더러. 캔버스가 프레임마다 iframe 으로 이 문서를 연다. 주고받는 것은 contract.mjs 에 있다.
import { PROBLEMS, READY, RENDER, RENDERED, componentFile } from './contract.mjs';
import { nestingCycle, parseMeta, propStyles, undefinedTags, violationMessage } from './frame-logic.mjs';

const send = (message) => parent.postMessage(message, location.origin);

let frameFile = '';
// 그리기를 마칠 때까지 모아 RENDERED 로 보내고, 그 뒤에 찾은 문제는 바로 PROBLEMS 로 보낸다.
let unsent = [];
function report(file, message) {
  if (unsent) unsent.push({ file, message });
  else send({ type: PROBLEMS, problems: [{ file, message }] });
}

addEventListener('error', (e) => report(frameFile, e.message));
addEventListener('unhandledrejection', (e) => report(frameFile, String(e.reason?.message ?? e.reason)));
document.addEventListener('securitypolicyviolation', (e) => report(frameFile, violationMessage(e)));

// 프레임 안의 링크가 이 문서를 다른 곳으로 보내지 않게 한다. 도구 창으로 나가는 이동은 iframe 의 sandbox 가 막는다.
document.addEventListener('click', (e) => {
  if (e.composedPath().some((node) => node.localName === 'a' || node.localName === 'area')) e.preventDefault();
}, true);

const BASE_CSS = '*, *::before, *::after { box-sizing: border-box; }\n';

// CSP 가 스크립트를 막지만, 막힌 스크립트도 문서에 남지 않게 지운다.
function withoutScripts(root, file) {
  const scripts = root.querySelectorAll('script');
  if (scripts.length) report(file, `스크립트는 실행하지 않는다 (<script> ${scripts.length}개)`);
  scripts.forEach((s) => s.remove());
  return root;
}

function parseComponent(name, src) {
  const doc = new DOMParser().parseFromString(src, 'text/html');
  const template = doc.querySelector('template');
  if (!template) throw new Error('<template> 이 없다');
  return {
    meta: parseMeta(doc.querySelector('script[data-meta]')?.textContent ?? null),
    template: withoutScripts(template.content, componentFile(name)),
    css: BASE_CSS + (doc.querySelector('style')?.textContent ?? ''),
  };
}

function hostTags(el) {
  const tags = [];
  for (let host = el.getRootNode().host; host; host = host.getRootNode().host) tags.push(host.localName);
  return tags;
}

function mount(el, def) {
  const cycle = nestingCycle(el.localName, hostTags(el));
  if (cycle) throw new Error(`자기 자신을 담는다 (${cycle.join(' → ')})`);
  const root = el.attachShadow({ mode: 'open' });
  root.append(Object.assign(document.createElement('style'), { textContent: def.css }), document.importNode(def.template, true));
  const attrs = Object.fromEntries([...el.attributes].map((a) => [a.name, a.value]));
  for (const [name, value] of Object.entries(propStyles(def.meta.props, attrs))) {
    if (value == null) el.style.removeProperty(name);
    else el.style.setProperty(name, value);
  }
  for (const node of root.querySelectorAll('[data-bind]')) {
    const value = el.getAttribute(node.dataset.bind);
    if (value != null) node.textContent = value;
  }
}

// custom element 콜백 안의 예외는 호출한 쪽으로 오지 않고 콘솔에만 찍힌다.
function defineComponent({ name, src }) {
  const def = parseComponent(name, src);
  customElements.define(name, class extends HTMLElement {
    connectedCallback() {
      if (this.shadowRoot) return;
      try {
        mount(this, def);
      } catch (e) {
        report(componentFile(name), `${frameFile} 에서 ${e.message}`);
      }
    }
  });
}

function allTags(root) {
  return [...root.querySelectorAll('*')].flatMap((el) => [el.localName, ...(el.shadowRoot ? allTags(el.shadowRoot) : [])]);
}

function render({ frame: { file, src }, tokens, components }) {
  frameFile = file;
  document.head.append(Object.assign(document.createElement('style'), { textContent: tokens }));
  customElements.define('hunsu-frame', class extends HTMLElement {});
  for (const component of components) {
    try {
      defineComponent(component);
    } catch (e) {
      report(componentFile(component.name), e.message);
    }
  }
  const tree = new DOMParser().parseFromString(src, 'text/html').querySelector('hunsu-frame');
  if (!tree) throw new Error('<hunsu-frame> 이 없다');
  document.body.append(withoutScripts(document.importNode(tree, true), file));
  const missing = undefinedTags(allTags(document.body), (tag) => !!customElements.get(tag));
  if (missing.length) report(file, `정의되지 않은 컴포넌트 ${missing.map((t) => `<${t}>`).join(', ')}`);
}

addEventListener('message', (e) => {
  if (e.source !== parent || e.origin !== location.origin || e.data?.type !== RENDER) return;
  try {
    render(e.data.input);
  } catch (err) {
    report(frameFile, err.message);
  }
  send({ type: RENDERED, output: { problems: unsent } });
  unsent = null;
});

send({ type: READY });
