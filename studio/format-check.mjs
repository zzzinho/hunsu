// 프로젝트 파일이 형식에 맞는가. 틀리면 조용히 다르게 그려지는 것을 찾는다. DOM 을 쓰지 않는다.
//
//   project   = { tokens: css, components: Map<이름, Component>, unreadable: [이름], frames: Map<이름, Frame> }
//   unreadable 은 파일은 있지만 읽지 못한 컴포넌트다. 그 까닭은 읽은 쪽이 따로 알린다.
//   Component = { states: [이름], props: { 이름: 단위 }, css, tree: Node, counts }
//   Frame     = { tree: Node, counts }
//   counts    = { 하나만 읽는 태그: 파일에 있는 수 }
//   Node      = { tag, attrs: { 이름: 값 }, children: [Node], text: 바로 아래의 글 }
import { isName } from './address.mjs';
import { componentFile, frameFile } from './contract.mjs';
import { unmatchedBraces } from './css-logic.mjs';
import { REMOVED_TAGS } from './frame-logic.mjs';
import { resourceAddresses } from './resource-logic.mjs';

const NO_TREE = { tag: 'template', attrs: {}, children: [], text: '' };
const walk = (node) => [node, ...node.children.flatMap(walk)];

function label({ tag, attrs }) {
  const name = ['data-i', 'data-node'].find((a) => attrs[a]);
  return name ? `<${tag} ${name}="${attrs[name]}">` : `<${tag}>`;
}

function counts(values) {
  const n = new Map();
  for (const v of values) n.set(v, (n.get(v) ?? 0) + 1);
  return [...n].filter(([, count]) => count > 1);
}

// data: 주소는 아주 길 수 있다.
const shorten = (text) => (text.length > 120 ? `${text.slice(0, 120)}…` : text);

const withoutComments = (css) => css.replace(/\/\*[\s\S]*?\*\//g, '');
const definedTokens = (css) => [...withoutComments(css).matchAll(/(?:^|[{};\s])(--[^\s:;{}()]+)\s*:/g)].map((m) => m[1]);
const requiredTokens = (css) => [...withoutComments(css).replace(/"[^"\n]*"|'[^'\n]*'/g, '').matchAll(/var\(\s*(--[^\s,)]+)\s*\)/g)].map((m) => m[1]);

// 스타일시트, style 속성, 그림 속성(fill="var(--x)")을 모두 모은다.
function cssOf({ css = '', tree }) {
  const nodes = walk(tree);
  return [css, ...nodes.filter((n) => n.tag === 'style').map((n) => n.text), ...nodes.flatMap((n) => Object.values(n.attrs))].join(';\n');
}

function undefinedTokens(css, known) {
  const defined = new Set([...known, ...definedTokens(css)]);
  return [...new Set(requiredTokens(css))].filter((name) => !defined.has(name))
    .map((name) => `정의되지 않은 토큰 ${name}. tokens.css 에 더하거나 이름을 고친다`);
}

function undeclaredStates({ tree }, { components }) {
  return walk(tree).flatMap((node) => {
    const { state } = node.attrs;
    const states = components.get(node.tag)?.states;
    if (state == null || !states || states.includes(state)) return [];
    const file = componentFile(node.tag);
    return states.length
      ? `${label(node)} 의 상태 "${state}" 는 선언되지 않았다. ${states.join(', ')} 가운데 하나로 바꾸거나 ${file} 의 states 에 더한다`
      : `${label(node)} 의 상태 "${state}" 는 선언되지 않았다. state 를 지우거나 ${file} 의 states 에 더한다`;
  });
}

function undeclaredStateSelectors({ css, states }) {
  const used = [...withoutComments(css).matchAll(/:host\([^)]*\[state\s*=\s*["']?([^"'\]]+)["']?\]/g)].map((m) => m[1].trim());
  return [...new Set(used)].filter((state) => !states.includes(state))
    .map((state) => `스타일의 :host([state="${state}"]) 는 선언되지 않은 상태다. states 에 "${state}" 를 더하거나 선택자를 고친다`);
}

function unslottedChildren({ tree }, { components }) {
  return walk(tree).flatMap((host) => {
    const component = components.get(host.tag);
    if (!component) return [];
    const slots = walk(component.tree).filter((n) => n.tag === 'slot').map((n) => n.attrs.name ?? '');
    const missing = (slot) => {
      const named = slots.filter(Boolean);
      return `<${host.tag}> 에 ${slot ? `slot "${slot}" 이` : '이름 없는 slot 이'} 없다. 있는 slot: ${named.join(', ') || (slots.length ? '이름 없는 slot' : '없음')}`;
    };
    const children = host.children.filter((c) => !slots.includes(c.attrs.slot ?? ''))
      .map((c) => `${label(c)} 가 화면에 나오지 않는다. ${missing(c.attrs.slot)}`);
    if (host.text && !slots.includes('')) children.push(`${label(host)} 안의 글 "${host.text}" 이 화면에 나오지 않는다. ${missing('')}`);
    return children;
  });
}

const invalidNames = (attr) => ({ tree }) => walk(tree).map((n) => n.attrs[attr]).filter((name) => name != null && !isName(name))
  .map((name) => `${attr} "${name}" 는 주소가 될 수 없다. 영문자·숫자·_·- 로 64자까지 쓴다`);

function repeatedInstances({ tree }) {
  const paths = [];
  const visit = (node, parent) => {
    const name = node.attrs['data-i'];
    const path = isName(name) ? [...parent, name] : parent;
    if (path !== parent) paths.push(path.join('/'));
    node.children.forEach((child) => visit(child, path));
  };
  visit(tree, []);
  return counts(paths).map(([path, n]) => `data-i "${path.split('/').at(-1)}" 가 겹친다 (주소 ${path} 가 ${n}개). 서로 다른 이름을 준다`);
}

const repeatedNodes = ({ tree }) => counts(walk(tree).map((n) => n.attrs['data-node']).filter(isName))
  .map(([name, n]) => `data-node "${name}" 가 ${n}개다. 컴포넌트 안에서 서로 다른 이름을 준다`);

// blocks 는 브라우저가 같은 일을 막았을 때 알리는 주소다. canvas-logic.mjs 가 그 알림을 거른다.
const INLINE_SCRIPT = 'inline:';

function removedTags({ tree }) {
  const tags = walk(tree).map((node) => node.tag);
  return REMOVED_TAGS.map((tag) => [tag, tags.filter((t) => t === tag).length]).filter(([, n]) => n)
    .map(([tag, n]) => (tag === 'script'
      ? { message: `스크립트는 실행하지 않는다 (<script> ${n}개). 지운다`, blocks: INLINE_SCRIPT }
      : `<${tag}> 은 그리지 않는다 (${n}개). 지운다`));
}

const resources = (source) => resourceAddresses(source)
  .map((address) => ({ message: `자원 ${shorten(address)} 를 불러오지 않는다. 그림은 인라인 SVG 나 data: 로 넣는다`, blocks: address }));

const repeatedParts = ({ counts = {} }) => Object.entries(counts).filter(([, n]) => n > 1)
  .map(([tag, n]) => `<${tag}> 이 ${n}개다. 첫 번째만 쓰므로 하나로 합친다`);

function brokenBraces({ css = '', tree }) {
  return [css, ...walk(tree).filter((n) => n.tag === 'style').map((n) => n.text)].flatMap((sheet) => {
    const { unclosed, stray } = unmatchedBraces(sheet);
    const found = [unclosed && `닫지 않은 { 가 ${unclosed}개`, stray && `짝이 없는 } 가 ${stray}개`].filter(Boolean);
    return found.length ? [`스타일의 중괄호가 맞지 않는다. ${found.join(', ')}다`] : [];
  });
}

// on 으로 시작하는 속성이 모두 핸들러는 아니다 (online).
const HANDLER = /^on(abort|animation|before|blur|change|click|context|dbl|drag|drop|error|focus|input|key|load|mouse|pointer|reset|scroll|submit|toggle|touch|transition|wheel)/;

const scriptAttributes = ({ tree }) => walk(tree).flatMap((node) => Object.entries(node.attrs)
  .filter(([name, value]) => HANDLER.test(name) || /^\s*javascript:/i.test(value))
  .map(([name]) => ({ message: `${label(node)} 의 ${name} 속성은 실행하지 않는다. 지운다`, blocks: INLINE_SCRIPT })));

// custom element 이름에는 - 가 있고, HTML 의 내장 태그에는 없다. hunsu-frame 은 도구가 정의한다.
function undefinedComponents({ tree }, { components, unreadable }) {
  const tags = walk(tree).map((n) => n.tag).filter((tag) => tag.includes('-') && tag !== 'hunsu-frame');
  return [...new Set(tags)].filter((tag) => !components.has(tag) && !unreadable.includes(tag))
    .map((tag) => `정의되지 않은 컴포넌트 <${tag}>. ${componentFile(tag)} 을 만들거나 이름을 고친다`);
}

// 검사 하나는 (파일의 내용, 프로젝트) 를 받아 문제의 설명이나 { message, blocks } 를 돌려준다.
const STYLE = [brokenBraces, resources];
const SHARED = [
  repeatedParts,
  ...STYLE,
  removedTags,
  scriptAttributes,
  undefinedComponents,
  undeclaredStates,
  (source, { tokens }) => undefinedTokens(cssOf(source), [...definedTokens(tokens), ...Object.keys(source.props ?? {}).map((p) => `--${p}`)]),
  unslottedChildren,
];
const COMPONENT = [...SHARED, undeclaredStateSelectors, invalidNames('data-node'), repeatedNodes];
const FRAME = [...SHARED, invalidNames('data-i'), repeatedInstances];

export function checkFormat(project) {
  const run = (checks, file, source) => checks.flatMap((check) => check(source, project))
    .map((found) => ({ file, ...(typeof found === 'string' ? { message: found } : found) }));
  return [
    ...run(STYLE, 'tokens.css', { css: project.tokens, tree: NO_TREE }),
    ...undefinedTokens(project.tokens, []).map((message) => ({ file: 'tokens.css', message })),
    ...[...project.components].flatMap(([name, component]) => run(COMPONENT, componentFile(name), component)),
    ...[...project.frames].flatMap(([name, frame]) => run(FRAME, frameFile(name), frame)),
  ];
}
