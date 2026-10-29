import { toolForKey } from './tools.mjs';
import { zoomForKey } from './zoom.mjs';

// 키 하나로 할 일을 [이름, 값] 으로 돌려준다. 없으면 null.
export function keyAction(event, { zoom, typing, dialog }) {
  if (dialog) return null;
  if (event.metaKey || event.ctrlKey) {
    if (event.key === '\\') return ['panel', 'focus'];
    const next = zoomForKey(event.key, zoom);
    return next === null ? null : ['zoom', next];
  }
  if (event.altKey || typing) return null;
  if (event.key === 'Escape') return ['clear'];
  const tool = toolForKey(event.key);
  return tool ? ['tool', tool] : null;
}
