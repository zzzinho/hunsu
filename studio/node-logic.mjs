// 잰 값 가운데 에이전트가 앱으로 옮길 때 뜻이 있는 것을 고른다. DOM 을 쓰지 않는다.

// 물려받는 속성. 부모와 같으면 뺀다.
const INHERITED = ['color', 'font-family', 'font-size', 'font-weight', 'font-style', 'line-height', 'letter-spacing', 'text-align',
  'text-transform', 'white-space', 'visibility', 'fill', 'stroke', 'stroke-width'];
// 글을 옮기는 데 늘 필요한 속성. 물려받았어도 글이 있으면 남긴다.
const TEXT = ['font-size', 'color'];
// 물려받지 않는 속성과 적지 않을 값.
const DEFAULTS = {
  display: ['block', 'inline', 'inline-block', 'none', 'contents'],
  'flex-direction': ['row'], 'flex-wrap': ['nowrap'], flex: ['0 1 auto'], order: ['0'],
  'align-items': ['normal'], 'justify-content': ['normal'], 'justify-items': ['normal', 'legacy'], 'align-self': ['auto'], gap: ['normal'],
  'grid-template-columns': ['none'], 'grid-template-rows': ['none'],
  position: ['static'], 'z-index': ['auto'],
  padding: ['0px'], margin: ['0px'],
  'min-width': ['auto', '0px'], 'min-height': ['auto', '0px'], 'max-width': ['none'], 'max-height': ['none'],
  overflow: ['visible'], 'text-overflow': ['clip'], 'object-fit': ['fill'],
  'background-color': ['rgba(0, 0, 0, 0)'], 'background-image': ['none'],
  'border-radius': ['0px'], 'box-shadow': ['none'], opacity: ['1'], 'text-decoration-line': ['none'],
  transform: ['none', 'matrix(1, 0, 0, 1, 0, 0)'], filter: ['none'], 'backdrop-filter': ['none'],
};
const SIDES = ['border-top', 'border-right', 'border-bottom', 'border-left'];

export const INHERITED_PROPERTIES = INHERITED;
export const MEASURED_PROPERTIES = [...INHERITED, ...Object.keys(DEFAULTS), ...SIDES, 'width', 'height'];

function borders(own) {
  const sides = SIDES.filter((side) => own[side] && !own[side].startsWith('0px'));
  const same = sides.length === SIDES.length && new Set(sides.map((side) => own[side])).size === 1;
  return same ? [['border', own[SIDES[0]]]] : sides.map((side) => [side, own[side]]);
}

const onlyMoved = (transform) => transform === 'none' || transform.startsWith('matrix(1, 0, 0, 1,');

export function visibleStyle(own, inherited, hasText) {
  const differs = INHERITED.filter((p) => p in own && own[p] !== inherited[p]);
  const set = Object.keys(DEFAULTS).filter((p) => p in own && !DEFAULTS[p].includes(own[p]));
  const size = onlyMoved(own.transform ?? 'none') ? [] : ['width', 'height'];
  return Object.fromEntries([
    ...[...(hasText ? TEXT : []), ...differs, ...set, ...size].map((p) => [p, own[p]]),
    ...borders(own),
  ]);
}

// 움직이는 요소를 어느 모습으로 재는가. 멈춘 것은 사용자가 보는 그대로 잰다.
export function animationPhase({ playState, endTime }) {
  if (playState === 'paused') return 'now';
  return endTime === Infinity ? 'none' : 'end';
}

const round = (n) => Math.round(n * 10) / 10 + 0;

export const relativeRect = (rect, origin) => [rect.x - origin.x, rect.y - origin.y, rect.width, rect.height].map(round);

export function unionRect(rects) {
  if (rects.length === 0) return null;
  const x = Math.min(...rects.map((r) => r.x));
  const y = Math.min(...rects.map((r) => r.y));
  return { x, y, width: Math.max(...rects.map((r) => r.x + r.width)) - x, height: Math.max(...rects.map((r) => r.y + r.height)) - y };
}

const MAX_TEXT = 200;
export const nodeText = (text) => [...text.replace(/\s+/g, ' ').trim()].slice(0, MAX_TEXT).join('');
