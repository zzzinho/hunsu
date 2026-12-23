// 어느 원문이 어떤 컴포넌트를 쓰는가. DOM 을 쓰지 않는다.

const customTags = (src) => [...src.replace(/<!--[\s\S]*?-->/g, '').matchAll(/<([a-z][a-z0-9]*-[a-z0-9-]*)/gi)].map((m) => m[1].toLowerCase());

export function usedComponents(src, components) {
  const used = new Set();
  const visit = (text) => {
    for (const tag of customTags(text)) {
      if (used.has(tag) || !components.has(tag)) continue;
      used.add(tag);
      visit(components.get(tag));
    }
  };
  visit(src);
  return used;
}

export function framesUsing(component, { components, frames }) {
  return [...frames].filter(([, src]) => usedComponents(src, components).has(component)).map(([name]) => name);
}
