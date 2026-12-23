// 프로젝트 파일의 원문을 읽는다. 캔버스의 형식 검사와 렌더러가 같은 방법으로 읽는다.
import { parseMeta } from './frame-logic.mjs';

const parse = (src) => new DOMParser().parseFromString(src, 'text/html');

const countOf = (doc, tags) => Object.fromEntries(tags.map((tag) => [tag, doc.querySelectorAll(tag).length]));

export function parseComponent(src) {
  const doc = parse(src);
  const template = doc.querySelector('template');
  if (!template) throw new Error('<template> 이 없다');
  return {
    ...parseMeta(doc.querySelector('script[data-meta]')?.textContent ?? null),
    template: template.content,
    css: doc.querySelector('style')?.textContent ?? '',
    counts: countOf(doc, ['template', 'style']),
  };
}

export function parseFrame(src) {
  const doc = parse(src);
  const frame = doc.querySelector('hunsu-frame');
  if (!frame) throw new Error('<hunsu-frame> 이 없다');
  return { frame, counts: countOf(doc, ['hunsu-frame']) };
}

// 형식 검사가 읽는 Node (format-check.mjs). 템플릿 안의 템플릿은 내용이 따로 있다.
export function treeOf(node) {
  return {
    tag: node.localName ?? 'template',
    attrs: Object.fromEntries([...(node.attributes ?? [])].map((a) => [a.name, a.value])),
    children: [...(node instanceof HTMLTemplateElement ? node.content : node).children].map(treeOf),
    text: [...node.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE).map((n) => n.data).join('').trim(),
  };
}
