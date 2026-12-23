// 프로젝트 파일의 원문을 읽는다. 캔버스의 형식 검사와 렌더러가 같은 방법으로 읽는다.
import { parseMeta } from './frame-logic.mjs';

const parse = (src) => new DOMParser().parseFromString(src, 'text/html');

export function parseComponent(src) {
  const doc = parse(src);
  const template = doc.querySelector('template');
  if (!template) throw new Error('<template> 이 없다');
  return {
    ...parseMeta(doc.querySelector('script[data-meta]')?.textContent ?? null),
    template: template.content,
    css: doc.querySelector('style')?.textContent ?? '',
  };
}

export function parseFrame(src) {
  const frame = parse(src).querySelector('hunsu-frame');
  if (!frame) throw new Error('<hunsu-frame> 이 없다');
  return frame;
}

// 형식 검사가 읽는 Node (format-check.mjs).
export function treeOf(node) {
  return {
    tag: node.localName ?? 'template',
    attrs: Object.fromEntries([...(node.attributes ?? [])].map((a) => [a.name, a.value])),
    children: [...node.children].map(treeOf),
    text: [...node.childNodes].filter((n) => n.nodeType === Node.TEXT_NODE).map((n) => n.data).join('').trim(),
  };
}
