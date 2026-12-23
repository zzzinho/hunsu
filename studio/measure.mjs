// 그린 프레임을 잰다. 무엇을 남길지는 node-logic.mjs 가 정한다.
import { INHERITED_PROPERTIES, MEASURED_PROPERTIES, animationPhase, nodeText, relativeRect, unionRect, visibleStyle } from './node-logic.mjs';

const SETTLE_LIMIT_MS = 2000;

const elementsIn = (root) => [...root.querySelectorAll('*')].flatMap((el) => [el, ...(el.shadowRoot ? elementsIn(el.shadowRoot) : [])]);

const imageDone = (img) => img.complete || new Promise((done) => ['load', 'error'].forEach((type) => img.addEventListener(type, done, { once: true })));

// 글꼴과 그림이 배치를 바꿀 수 있어 기다린다. 화면이 가려진 탭에서는 requestAnimationFrame 이 돌지 않으므로 쓰지 않는다.
export async function settled(frame) {
  frame.getBoundingClientRect();
  const images = elementsIn(frame).filter((el) => el.localName === 'img');
  await Promise.race([
    Promise.all([document.fonts.ready, ...images.map(imageDone)]),
    new Promise((done) => setTimeout(done, SETTLE_LIMIT_MS)),
  ]);
}

// 애니메이션을 잴 모습으로 옮긴다. 돌려주는 함수가 되돌린다.
function holdAnimations(frame) {
  const roots = [document, ...elementsIn(frame).map((el) => el.shadowRoot).filter(Boolean)];
  const restores = roots.flatMap((root) => root.getAnimations()).map((animation) => {
    const { effect, currentTime, playState } = animation;
    const phase = animationPhase({ playState, endTime: effect.getComputedTiming().endTime });
    if (phase === 'now') return () => {};
    if (phase === 'none') {
      animation.effect = null;
      return () => { animation.effect = effect; animation.currentTime = currentTime; };
    }
    animation.finish();
    return () => {
      animation.currentTime = currentTime;
      if (playState === 'running') animation.play();
    };
  });
  return () => restores.forEach((restore) => restore());
}

const flatParent = (el) => el.assignedSlot ?? el.parentElement ?? el.getRootNode().host ?? null;

function flatChildren(el) {
  if (el.localName === 'slot' && el.assignedNodes().length) return el.assignedNodes();
  return [...(el.shadowRoot ?? el).childNodes];
}

function boxOf(node) {
  if (node.nodeType === Node.TEXT_NODE) {
    const range = document.createRange();
    range.selectNode(node);
    return range.getClientRects().length ? range.getBoundingClientRect() : null;
  }
  if (node.nodeType !== Node.ELEMENT_NODE) return null;
  if (getComputedStyle(node).display === 'contents') return unionRect(flatChildren(node).map(boxOf).filter(Boolean));
  return node.getClientRects().length ? node.getBoundingClientRect() : null;
}

export function rectOf(el, frame) {
  const box = boxOf(el);
  return box && relativeRect(box, frame.getBoundingClientRect());
}

function read(el, properties) {
  const style = getComputedStyle(el);
  return Object.fromEntries(properties.map((p) => [p, style.getPropertyValue(p)]));
}

function browserDefaults() {
  const probe = document.createElement('div');
  probe.style.all = 'initial';
  document.body.append(probe);
  const values = read(probe, INHERITED_PROPERTIES);
  probe.remove();
  return values;
}

// entries 는 address.mjs 의 것이다.
export function measure(frame, entries) {
  const release = holdAnimations(frame);
  try {
    const defaults = browserDefaults();
    const measured = new Map();
    const inheritedBy = (el) => {
      let from = flatParent(el);
      while (from && !measured.has(from)) from = flatParent(from);
      return measured.get(from) ?? defaults;
    };
    return entries.map(({ path, parent, el }) => {
      const own = read(el, MEASURED_PROPERTIES);
      measured.set(el, own);
      const node = { path, parent, ...(el.shadowRoot && { component: el.localName }) };
      const rect = rectOf(el, frame);
      if (!rect) return { ...node, hidden: true };
      const text = el.children.length || el.shadowRoot ? '' : nodeText(el.textContent);
      const style = visibleStyle(own, inheritedBy(el), !!text);
      return { ...node, rect, ...(text && { text }), ...(Object.keys(style).length && { style }) };
    });
  } finally {
    release();
  }
}
