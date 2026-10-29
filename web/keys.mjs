import { toolForKey } from './tools.mjs';
import { zoomForKey } from './zoom.mjs';

// 키 하나로 할 일을 [이름, 값] 으로 돌려준다. 없으면 null.
// 요소를 고르면 초점이 요청 입력창으로 가므로 그 입력창의 Esc 도 선택 해제다.
export function keyAction(event, { zoom, typing, prompt, dialog }) {
  if (dialog) return null;
  if (event.metaKey || event.ctrlKey) {
    if (event.key === '\\') return ['panel', 'focus'];
    const next = zoomForKey(event.key, zoom);
    return next === null ? null : ['zoom', next];
  }
  if (event.altKey || event.isComposing) return null;
  if (event.key === 'Escape' && (prompt || !typing)) return ['clear'];
  if (typing) return null;
  const tool = toolForKey(event.key);
  return tool ? ['tool', tool] : null;
}
