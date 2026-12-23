// 캔버스 위의 프레임 하나. 제목, iframe, 외곽선을 놓고 그 iframe 의 렌더러와 메시지를 주고받는다.
import { CLEAR, HOVER, MARK, MARKED, PICK, PROBLEMS, READY, RENDER, RENDERED, SCROLLED } from './contract.mjs';

const DRAW_LIMIT_MS = 10000;

const receivers = new Map();
addEventListener('message', (e) => {
  if (e.origin === location.origin) receivers.get(e.source)?.[e.data?.type]?.(e.data);
});

function element(tag, className, props = {}) {
  return Object.assign(document.createElement(tag), { className, ...props });
}

// sandbox 에 allow-top-navigation·allow-forms·allow-popups 가 없어 프레임 안의 링크와 폼이 도구 창을 옮기지 못한다.
// allow-same-origin 은 렌더러 모듈을 같은 출처로 불러오는 데 쓴다. 프로젝트의 스크립트는 CSP 가 막는다.
function rendererFrame(title) {
  const iframe = element('iframe', 'frame-drawing', { src: 'frame.html', title, tabIndex: -1 });
  iframe.setAttribute('sandbox', 'allow-scripts allow-same-origin');
  return iframe;
}

function place(outline, rect) {
  outline.hidden = !rect;
  if (rect) ['--x', '--y', '--rw', '--rh'].forEach((name, i) => outline.style.setProperty(name, rect[i]));
}

export class FrameView {
  #title = element('h2', 'frame-title');
  #screen = element('div', 'frame-screen');
  #hover = element('div', 'outline outline-hover', { hidden: true });
  #selected = element('div', 'outline outline-selected', { hidden: true });
  #box = element('div', 'frame-box');
  #error = element('p', 'frame-error', { hidden: true });
  #on;
  #iframe = null;
  #scroll = [];
  #marked = null;

  element = element('section', 'frame-card');
  info = null;
  input = null;
  // 지금 프로젝트의 내용으로 그렸는가. 아니면 화면에는 앞의 그림이나 까닭이 보인다.
  drawn = false;
  nodes = [];
  problems = [];

  // on = { pick(path), clear(), problems() }
  constructor(on) {
    this.#on = on;
    const outlines = element('div', 'outlines');
    outlines.append(this.#hover, this.#selected);
    this.#box.append(this.#screen, outlines);
    this.element.append(this.#title, this.#box, this.#error);
  }

  // 새 iframe 이 다 그린 뒤 앞의 것과 바꾼다. custom element 는 다시 정의할 수 없어 iframe 을 새로 연다.
  // 그리지 못하면 앞의 그림을 남기고 false 를 돌려준다.
  async draw(info, input) {
    const iframe = rendererFrame(info.label);
    this.#size(iframe, info);
    if (!this.#iframe) this.#show(info);
    this.#screen.append(iframe);
    const output = await this.#rendered(iframe, input);
    if (!output) {
      this.#discard(iframe);
      Object.assign(this, { input: null, drawn: false });
      this.problems = [{ file: input.frame.file, message: `${DRAW_LIMIT_MS / 1000}초 안에 그리지 못했다. 새로고침한다` }];
      return false;
    }
    this.#show(info);
    iframe.classList.remove('frame-drawing');
    if (this.#iframe) this.#discard(this.#iframe);
    this.#iframe = iframe;
    place(this.#hover, null);
    Object.assign(this, { input, drawn: true, nodes: output.nodes, problems: output.problems });
    return true;
  }

  fail(label, message) {
    if (this.#iframe) this.#discard(this.#iframe);
    this.#iframe = null;
    Object.assign(this, { info: null, input: null, drawn: false, nodes: [], problems: [] });
    this.#title.textContent = label;
    this.#error.textContent = message;
    this.#error.hidden = false;
    this.#box.hidden = true;
  }

  // null 이면 외곽선을 지운다.
  mark(path) {
    this.#marked = path;
    if (path === null) place(this.#selected, null);
    this.#iframe?.contentWindow.postMessage({ type: MARK, path }, location.origin);
  }

  remove() {
    if (this.#iframe) this.#discard(this.#iframe);
    this.element.remove();
  }

  #show(info) {
    this.info = info;
    this.#title.textContent = info.label;
    this.#error.hidden = true;
    this.#box.hidden = false;
    this.#size(this.element, info);
  }

  #size(el, { width, height }) {
    el.style.setProperty('--w', width);
    el.style.setProperty('--h', height);
  }

  #discard(iframe) {
    receivers.delete(iframe.contentWindow);
    iframe.remove();
  }

  #rendered(iframe, input) {
    return new Promise((resolve) => {
      const timer = setTimeout(() => resolve(null), DRAW_LIMIT_MS);
      const { contentWindow } = iframe;
      receivers.set(contentWindow, {
        [READY]: () => contentWindow.postMessage({ type: RENDER, input, scroll: this.#scroll }, location.origin),
        [RENDERED]: ({ output }) => { clearTimeout(timer); resolve(output); },
        [PROBLEMS]: ({ problems }) => { this.problems = [...this.problems, ...problems]; this.#on.problems(); },
        [HOVER]: ({ rect }) => place(this.#hover, rect),
        [PICK]: ({ path }) => this.#on.pick(path),
        [CLEAR]: () => this.#on.clear(),
        [MARKED]: ({ rect }) => { if (this.#marked !== null) place(this.#selected, rect); },
        [SCROLLED]: ({ scroll }) => { this.#scroll = scroll; },
      });
    });
  }
}
