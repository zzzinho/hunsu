// 오른쪽 패널에 보일 것을 고른다. DOM 을 쓰지 않는다.
import { frameOf, pathOf } from './address.mjs';
import { componentFile, frameFile } from './contract.mjs';
import { framesUsing } from './usage-logic.mjs';

const lastName = (path) => path.split(/[/#]/).at(-1);

// view 는 그 프레임의 { nodes, info } 다. 요소가 없으면 null.
export function selectionDetail(address, { nodes, info }, project) {
  const path = pathOf(address);
  const byPath = new Map([['', { path: '', rect: [0, 0, info.width, info.height] }], ...nodes.map((n) => [n.path, n])]);
  const node = byPath.get(path);
  if (!node) return null;
  const steps = [];
  for (let at = node; at; at = byPath.get(at.parent)) steps.unshift(at);
  const name = steps.findLast((step) => step.component)?.component;
  return {
    address,
    crumbs: steps.map((step) => ({ label: step.path ? lastName(step.path) : '프레임', path: step.path })),
    component: name ? { name, file: componentFile(name), frames: framesUsing(name, project) } : null,
    frameFile: frameFile(frameOf(address)),
    rect: node.rect ?? null,
    text: node.text ?? '',
    style: Object.entries(node.style ?? {}),
  };
}

const WHO = { agent: '에이전트', user: '사용자' };

export function changeRows({ changes, undoable }) {
  return changes.map(({ seq, note, by, files, undoes }) => ({
    seq,
    note,
    files: files.join(', '),
    who: WHO[by] + (undoes ? ` · ${undoes}번을 되돌림` : ''),
    undoable: seq === undoable,
  }));
}
