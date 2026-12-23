// 프레임 하나를 그리는 렌더러. 캔버스가 프레임마다 iframe 으로 이 문서를 연다. 주고받는 것은 contract.mjs 에 있다.
import { indexAddresses } from './address.mjs';
import { CLEAR, HOVER, MARK, MARKED, PICK, PROBLEMS, READY, RENDER, RENDERED, SCROLLED, componentFile } from './contract.mjs';
import { REMOVED_TAGS, nestingCycle, propStyles, violationMessage } from './frame-logic.mjs';
import { measure, rectOf, settled } from './measure.mjs';
import { watchPointer } from './pointer.mjs';
import { parseComponent, parseFrame } from './source.mjs';

const send = (message) => parent.postMessage(message, location.origin);

let frameFile = '';
// 그리기를 마칠 때까지 모아 RENDERED 로 보내고, 그 뒤에 찾은 문제는 바로 PROBLEMS 로 보낸다.
let unsent = [];
function report(file, message, more = {}) {
  const problem = { file, message, ...more };
  if (unsent) unsent.push(problem);
  else send({ type: PROBLEMS, problems: [problem] });
}

addEventListener('error', (e) => report(frameFile, e.message));
addEventListener('unhandledrejection', (e) => report(frameFile, String(e.reason?.message ?? e.reason)));
document.addEventListener('securitypolicyviolation', (e) => report(frameFile, violationMessage(e), { blocked: e.blockedURI }));

const BASE_CSS = '*, *::before, *::after { box-sizing: border-box; }\n';

// 있다는 것은 캔버스의 형식 검사가 알린다. 템플릿 안의 템플릿은 querySelectorAll 이 보지 않는다.
function withoutRemoved(root) {
  root.querySelectorAll(REMOVED_TAGS.join()).forEach((el) => el.remove());
  root.querySelectorAll('template').forEach((template) => withoutRemoved(template.content));
  return root;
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
  root.append(Object.assign(document.createElement('style'), { textContent: BASE_CSS + def.css }), withoutRemoved(document.importNode(def.template, true)));
  const attrs = Object.fromEntries([...el.attributes].map((a) => [a.name, a.value]));
  for (const [name, value] of Object.entries(propStyles(def.props, attrs))) {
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
  const def = parseComponent(src);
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
  const frame = withoutRemoved(document.importNode(parseFrame(src).frame, true));
  document.body.append(frame);
  return frame;
}

const elements = new Map([['', null]]);
let frame = null;
let marked = null;

const rectAt = (path) => rectOf(elements.get(path), frame);

function mark(path) {
  marked = path;
  if (path !== null) send({ type: MARKED, rect: rectAt(path) });
}

function scrollPositions() {
  return [...elements].filter(([, el]) => el.scrollLeft || el.scrollTop).map(([path, el]) => ({ path, left: el.scrollLeft, top: el.scrollTop }));
}

function restoreScroll(positions) {
  for (const { path, left, top } of positions) Object.assign(elements.get(path) ?? {}, { scrollLeft: left, scrollTop: top });
}

function startPointing(owner) {
  watchPointer({
    ownerOf: (el) => owner.get(el) ?? '',
    hover: (path) => send({ type: HOVER, path, rect: path === null ? null : rectAt(path) }),
    pick: (path) => send({ type: PICK, path }),
    clear: () => send({ type: CLEAR }),
  });
  addEventListener('scroll', () => {
    send({ type: SCROLLED, scroll: scrollPositions() });
    mark(marked);
  }, true);
}

async function draw({ input, scroll }) {
  frame = render(input);
  const { entries, owner } = indexAddresses(frame);
  elements.set('', frame);
  entries.forEach(({ path, el }) => elements.set(path, el));
  await settled(frame);
  const nodes = measure(frame, entries);
  restoreScroll(scroll);
  startPointing(owner);
  return nodes;
}

const handlers = {
  async [RENDER](message) {
    // null 이면 그리지 못한 것이다.
    let nodes = null;
    try {
      nodes = await draw(message);
    } catch (e) {
      report(frameFile, e.message);
    }
    send({ type: RENDERED, output: { problems: unsent, nodes } });
    unsent = null;
  },
  [MARK]: ({ path }) => mark(path),
};

addEventListener('message', (e) => {
  if (e.source !== parent || e.origin !== location.origin) return;
  handlers[e.data?.type]?.(e.data);
});

send({ type: READY });
