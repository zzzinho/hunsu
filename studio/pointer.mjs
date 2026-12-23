// 프레임 안의 포인터와 키를 가리키기로 바꾼다. 프로젝트의 버튼, 링크, 입력은 동작하지 않는다.

const BLOCKED = ['mousedown', 'mouseup', 'click', 'dblclick', 'auxclick', 'submit', 'dragstart'];

// ownerOf 는 요소가 쓰는 주소의 경로를 준다. 프레임의 빈 곳은 프레임 자체('')다.
export function watchPointer({ ownerOf, hover, pick, clear }) {
  const block = (e) => { e.preventDefault(); e.stopImmediatePropagation(); };
  BLOCKED.forEach((type) => addEventListener(type, block, true));

  let over = null;
  const moveTo = (path) => {
    if (path === over) return;
    over = path;
    hover(path);
  };
  addEventListener('pointermove', (e) => moveTo(ownerOf(e.composedPath()[0])), true);
  document.documentElement.addEventListener('pointerleave', () => moveTo(null));
  addEventListener('scroll', () => moveTo(null), true);

  // 비활성 버튼은 click 이 나지 않아 pointer 이벤트로 고른다. 터치로 스크롤하면 pointerup 이 오지 않는다.
  let pressed = null;
  addEventListener('pointerdown', (e) => { pressed = e.isPrimary && e.button === 0 ? ownerOf(e.composedPath()[0]) : null; }, true);
  addEventListener('pointerup', (e) => {
    const path = ownerOf(e.composedPath()[0]);
    if (pressed !== null && path === pressed) pick(path);
    pressed = null;
  }, true);

  addEventListener('keydown', (e) => { if (e.key === 'Escape') clear(); }, true);
}
