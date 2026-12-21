// 프로젝트 폴더를 한 번 읽어 프레임마다 iframe 을 놓는다. 프레임은 렌더러(frame.mjs)가 그 iframe 안에서 그린다.
import { PROBLEMS, READY, RENDERED, RENDER, componentFile, frameFile, renderInput } from './contract.mjs';
import { canvasScale, frameInfo, problemLines } from './canvas-logic.mjs';

const $ = (s) => document.querySelector(s);
const canvas = $('#canvas');

const problems = [];
function report(...found) {
  problems.push(...found);
  const lines = problemLines(problems);
  const list = $('#problems');
  list.hidden = lines.length === 0;
  list.replaceChildren(...lines.map((p) => Object.assign(document.createElement('li'), { textContent: p })));
}

async function read(path) {
  const r = await fetch(path);
  if (!r.ok) throw new Error(`${r.status} ${(await r.text()).trim()}`);
  return r;
}
const projectText = async (path) => (await read('/project/' + path)).text();

async function readAll(names, file) {
  const results = await Promise.allSettled(names.map((n) => projectText(file(n))));
  const texts = new Map();
  results.forEach((r, i) => {
    if (r.status === 'fulfilled') texts.set(names[i], r.value);
    else report({ file: file(names[i]), message: r.reason.message });
  });
  return texts;
}

const renderers = new Map();

addEventListener('message', (e) => {
  const frame = renderers.get(e.source);
  if (!frame || e.origin !== location.origin) return;
  if (e.data?.type === READY) e.source.postMessage({ type: RENDER, input: frame.input }, location.origin);
  if (e.data?.type === RENDERED) report(...e.data.output.problems);
  if (e.data?.type === PROBLEMS) report(...e.data.problems);
});

function card(label) {
  const el = Object.assign(document.createElement('section'), { className: 'frame-card' });
  el.append(Object.assign(document.createElement('h2'), { className: 'frame-title', textContent: label }));
  canvas.append(el);
  return el;
}

// sandbox 에 allow-top-navigation·allow-forms·allow-popups 가 없어 프레임 안의 링크와 폼이 도구 창을 옮기지 못한다.
// allow-same-origin 은 렌더러 모듈을 같은 출처로 불러오는 데 쓴다. 프로젝트의 스크립트는 CSP 가 막는다.
function frameView(info) {
  const el = card(info.label);
  el.style.setProperty('--w', info.width);
  el.style.setProperty('--h', info.height);
  const iframe = Object.assign(document.createElement('iframe'), { src: 'frame.html', title: info.label });
  iframe.setAttribute('sandbox', 'allow-scripts allow-same-origin');
  const box = Object.assign(document.createElement('div'), { className: 'frame-box' });
  box.append(iframe);
  el.append(box);
  return iframe;
}

function errorView(label, message) {
  card(label).append(Object.assign(document.createElement('p'), { className: 'frame-error', textContent: message }));
}

function frameAttrs(src) {
  const frame = new DOMParser().parseFromString(src, 'text/html').querySelector('hunsu-frame');
  if (!frame) throw new Error('<hunsu-frame> 이 없다');
  return { name: frame.getAttribute('name'), width: frame.getAttribute('width'), height: frame.getAttribute('height') };
}

let widths = [];
function fit() {
  const style = getComputedStyle(canvas);
  const available = canvas.clientWidth - 2 * parseFloat(style.getPropertyValue('--pad'));
  canvas.style.setProperty('--scale', canvasScale(widths, parseFloat(style.getPropertyValue('--gap')), available));
}
new ResizeObserver(fit).observe(canvas);

async function load() {
  const index = await (await read('/api/index')).json();
  const [tokens, components, frames] = await Promise.all([
    index.tokens ? projectText('tokens.css').catch((e) => (report({ file: 'tokens.css', message: e.message }), '')) : '',
    readAll(index.components, componentFile),
    readAll(index.frames, frameFile),
  ]);
  const project = { tokens, components, frames };

  for (const [name, src] of frames) {
    try {
      const info = frameInfo(frameAttrs(src), name);
      const iframe = frameView(info);
      renderers.set(iframe.contentWindow, { input: renderInput(project, name) });
      widths.push(info.width);
    } catch (e) {
      errorView(frameFile(name), e.message);
      report({ file: frameFile(name), message: e.message });
    }
  }
  fit();
  $('#status').textContent = `프레임 ${index.frames.length}개 · 컴포넌트 ${index.components.length}개`;
  if (index.frames.length === 0) $('#status').textContent += ' · frames/ 에 프레임이 없다';
}

load().catch((e) => {
  $('#status').textContent = '불러오지 못했다';
  report({ file: '/api/index', message: e.message });
});
