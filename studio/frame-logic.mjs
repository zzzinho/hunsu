// 프레임 렌더러의 판단. DOM 을 쓰지 않는다.

// 도구 화면을 안에 띄우거나, 문서를 옮기거나, 밖의 것을 불러오는 태그. 그리기 전에 지운다. srcdoc 은 CSP 의 frame-src 가 막지 못한다.
export const REMOVED_TAGS = ['script', 'iframe', 'frame', 'object', 'embed', 'meta', 'base', 'link'];

export function parseMeta(text) {
  if (text == null) return { states: [], props: {} };
  let meta;
  try {
    meta = JSON.parse(text);
  } catch (e) {
    throw new Error(`메타 JSON 을 읽지 못했다: ${e.message}`);
  }
  const states = meta.states ?? [];
  if (!Array.isArray(states)) throw new Error('메타의 states 는 목록이어야 한다');
  return { states, props: meta.props ?? {} };
}

export function propStyles(props, attrs) {
  return Object.fromEntries(Object.entries(props).map(([name, unit]) => [`--${name}`, attrs[name] == null ? null : attrs[name] + unit]));
}

// hosts 는 tag 를 담은 컴포넌트들이다. 가까운 것이 먼저다. 순환이면 바깥부터 tag 까지의 경로를 준다.
export function nestingCycle(tag, hosts) {
  const i = hosts.indexOf(tag);
  return i < 0 ? null : [...hosts.slice(0, i + 1).reverse(), tag];
}

// Chrome 은 인라인 <script> 와 javascript: 주소를 같은 지시어, 같은 blockedURI(inline)로 알린다.
const SCRIPT_KINDS = { 'script-src-attr': '인라인 이벤트 핸들러', 'script-src-elem': '<script>, javascript: 주소' };

// event 는 CSP 위반(securitypolicyviolation)이다.
export function violationMessage({ effectiveDirective, blockedURI }) {
  if (effectiveDirective.startsWith('script-src')) return `스크립트는 실행하지 않는다 (${SCRIPT_KINDS[effectiveDirective] ?? effectiveDirective})`;
  return `외부 자원은 불러오지 않는다 (${blockedURI})`;
}
