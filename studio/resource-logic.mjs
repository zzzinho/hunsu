// 원문이 불러오려는 자원의 주소. 프로젝트에는 그림 폴더가 없고 CSP 가 밖의 주소를 막으므로 모두 그려지지 않는다. DOM 을 쓰지 않는다.
import { cssAddresses } from './css-logic.mjs';
import { REMOVED_TAGS } from './frame-logic.mjs';

const CSS_ATTRIBUTES = ['style', 'fill', 'stroke', 'filter', 'mask', 'clip-path', 'marker-start', 'marker-mid', 'marker-end'];
const LINK_TAGS = ['a', 'area'];

// data: 그림의 주소에는 쉼표가 있다. 후보는 공백으로 끝난다.
const srcsetAddresses = (value) => [...value.matchAll(/[\s,]*(\S*[^\s,])(?:\s+[^,]*)?(?:,|$)/g)].map((m) => m[1]);
const one = (value) => [value.trim()];

const ATTRIBUTES = {
  src: one, srcset: srcsetAddresses, poster: one, background: one, href: one, 'xlink:href': one,
  ...Object.fromEntries(CSS_ATTRIBUTES.map((name) => [name, cssAddresses])),
};

// 링크의 주소는 불러오지 않고, 컴포넌트(이름에 - 가 있다)의 속성은 브라우저에 뜻이 없다.
function reads(tag, name) {
  if (CSS_ATTRIBUTES.includes(name)) return true;
  return !tag.includes('-') && !REMOVED_TAGS.includes(tag) && !(LINK_TAGS.includes(tag) && name.endsWith('href'));
}

function nodeAddresses({ tag, attrs, text }) {
  const inAttributes = Object.keys(ATTRIBUTES).filter((name) => attrs[name] != null && reads(tag, name)).flatMap((name) => ATTRIBUTES[name](attrs[name]));
  return tag === 'style' ? [...cssAddresses(text), ...inAttributes] : inAttributes;
}

// CSP 는 data: 가운데 그림과 글꼴만 받는다. javascript: 는 형식 검사가 스크립트로 알린다.
const loadsNothing = (address) => address === '' || /^(#|javascript:|data:(?!(video|audio|text)\/))/i.test(address);

const walk = (node) => [node, ...node.children.flatMap(walk)];

// source = { css, tree } (format-check.mjs 의 Component)
export function resourceAddresses({ css = '', tree }) {
  return [...new Set([...cssAddresses(css), ...walk(tree).flatMap(nodeAddresses)])].filter((address) => !loadsNothing(address));
}
