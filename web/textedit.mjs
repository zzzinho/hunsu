// 렌더 화면에 문구로 보이지 않는 요소. 원본과 렌더 문서에서 같은 기준으로 문구를 센다.
export const HIDDEN_TEXT = ['script', 'style', 'title', 'textarea', 'noscript', 'template'];

const TAG_START = /<(\/?)([a-zA-Z][^\s/>]*)|<[!?]/y;

const escapes = { '&': '&amp;', '<': '&lt;', '>': '&gt;', ' ': '&nbsp;' };
const escapeText = (text) => text.replace(/[&<> ]/g, (char) => escapes[char]);

// 따옴표는 = 바로 뒤에서만 속성값을 연다. data-x=it's 의 ' 는 글자다.
function tagEnd(source, from) {
  let quote = null;
  let afterEquals = false;
  for (let i = from; i < source.length; i++) {
    const char = source[i];
    if (quote) {
      if (char === quote) quote = null;
    } else if (char === '>') {
      return i + 1;
    } else if (char === '=') {
      afterEquals = true;
    } else if (afterEquals && (char === '"' || char === "'")) {
      quote = char;
      afterEquals = false;
    } else if (!/\s/.test(char)) {
      afterEquals = false;
    }
  }
  return source.length;
}

// <!--> 와 <!---> 는 그 자리에서 닫히는 빈 주석이다.
function commentEnd(source, from) {
  for (const empty of ['<!-->', '<!--->']) {
    if (source.startsWith(empty, from)) return from + empty.length;
  }
  const close = source.indexOf('-->', from + 4);
  return close < 0 ? source.length : close + 3;
}

function skipTo(source, pattern, from) {
  pattern.lastIndex = from;
  const found = pattern.exec(source);
  return found ? found.index : source.length;
}

function textSegments(source) {
  const segments = [];
  let start = 0;
  let i = 0;
  const flush = (end) => {
    if (end > start) segments.push({ start, end });
  };
  while (i < source.length) {
    if (source[i] !== '<') {
      i++;
      continue;
    }
    if (source.startsWith('<!--', i)) {
      flush(i);
      i = start = commentEnd(source, i);
      continue;
    }
    TAG_START.lastIndex = i;
    const tag = TAG_START.exec(source);
    if (!tag) {
      i++;
      continue;
    }
    flush(i);
    i = start = tagEnd(source, i + 1);
    const name = tag[2]?.toLowerCase();
    if (!tag[1] && HIDDEN_TEXT.includes(name)) i = start = skipTo(source, new RegExp(`</${name}[\\s/>]`, 'gi'), i);
  }
  flush(source.length);
  return segments;
}

const sameText = (a, b) => a.trim() === b.trim();

// 렌더 문서의 문구 노드 목록({ text, hidden })에서 index 번째가 같은 문구 중 몇 번째인지. replaceText 가 원본에서 같은 기준으로 찾는다.
export const occurrenceIn = (texts, index) =>
  texts.slice(0, index).filter(({ text, hidden }) => !hidden && sameText(text, texts[index].text)).length;

// 렌더 문서에서 같은 문구 중 occurrence 번째인 문구를 원본에서 찾아 바꾼다. 찾지 못하면 null.
export function replaceText(source, { text, occurrence, value }, decode) {
  if (!text.trim()) return null;
  const target = textSegments(source)
    .filter(({ start, end }) => sameText(decode(source.slice(start, end)), text))[occurrence];
  if (!target) return null;
  const raw = source.slice(target.start, target.end);
  const lead = raw.match(/^\s*/)[0];
  const trail = raw.slice(lead.length).match(/\s*$/)[0];
  return source.slice(0, target.start) + lead + escapeText(value.trim()) + trail + source.slice(target.end);
}

const TEXT_NODE = 3;

// 문구 하나만 가진 요소만 고친다. 그 문구 노드를 돌려준다.
export function editableText(childNodes) {
  const [node, ...rest] = childNodes;
  return node?.nodeType === TEXT_NODE && !rest.length && node.data.trim() ? node : null;
}

// 반영한 문구는 저장되면서 파일 변경으로 새로고침되므로, 고치는 동안 미룬 새로고침은 저장하지 않을 때만 한다.
export function editEnd({ commit, text, value, reloadPending }) {
  const save = commit && !sameText(value, text);
  return { restore: !commit, save, reload: reloadPending && !save };
}
