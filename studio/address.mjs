// 요소의 주소. <프레임>:<인스턴스>/<인스턴스>#<노드>
// 요소에서 쓰는 것은 dataset, children, shadowRoot 뿐이다.

export const isName = (name) => /^[A-Za-z0-9_-]{1,64}$/.test(name ?? '');

export const addressOf = (frame, path) => `${frame}:${path}`;
export const frameOf = (address) => address.slice(0, address.indexOf(':'));
export const pathOf = (address) => address.slice(address.indexOf(':') + 1);

// 이름을 읽는 속성과 경로를 잇는 방법은 요소가 놓인 트리마다 다르다.
const frameScope = { nameOf: (el) => el.dataset.i, join: (parent, name) => (parent ? `${parent}/${name}` : name) };
const shadowScope = (host) => ({ nameOf: (el) => el.dataset.node, join: (_, name) => `${host}#${name}` });
// 이름 없는 컴포넌트의 안은 바깥 컴포넌트의 노드처럼 읽히므로 주소를 주지 않는다.
const namelessScope = { nameOf: () => undefined };

// entries 는 주소가 있는 요소를 문서 순서로 담는다. owner 는 모든 요소가 쓰는 주소다.
export function indexAddresses(frame) {
  const entries = [];
  const owner = new Map([[frame, '']]);
  const taken = new Set();
  const visit = (el, scope, parent) => {
    const name = scope.nameOf(el);
    const named = isName(name);
    const path = named ? scope.join(parent, name) : parent;
    if (named && !taken.has(path)) {
      taken.add(path);
      entries.push({ path, parent, el });
    }
    owner.set(el, path);
    for (const child of el.shadowRoot?.children ?? []) visit(child, named ? shadowScope(path) : namelessScope, path);
    for (const child of el.children) visit(child, scope, path);
  };
  for (const child of frame.children) visit(child, frameScope, '');
  return { entries, owner };
}
