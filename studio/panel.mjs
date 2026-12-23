// 오른쪽 패널을 그린다. 무엇을 보일지는 panel-logic.mjs 가 정한다.

function h(tag, props = {}, ...children) {
  const el = Object.assign(document.createElement(tag), props);
  el.append(...children);
  return el;
}

const button = (label, onclick, props = {}) => h('button', { type: 'button', textContent: label, onclick, ...props });
const row = (name, ...value) => [h('dt', { textContent: name }), h('dd', {}, ...value)];

// 클립보드는 https 와 localhost 에서만 쓸 수 있다. 안 되면 주소를 골라 두어 바로 복사할 수 있게 한다.
async function copy(source, done) {
  try {
    await navigator.clipboard.writeText(source.textContent);
    done.textContent = '복사함';
  } catch {
    getSelection().selectAllChildren(source);
    done.textContent = '⌘C 로 복사';
  }
}

function addressRow(address) {
  const code = h('code', { textContent: address });
  const copyButton = button('복사', () => copy(code, copyButton));
  return h('div', { className: 'address' }, code, copyButton);
}

function crumbs(steps, select) {
  const items = steps.map(({ label, path }, i) => button(label, () => select(path), { disabled: i === steps.length - 1 }));
  return h('nav', { className: 'crumbs', ariaLabel: '선택한 요소의 경로' }, ...items);
}

function styleValue(value) {
  const color = value.match(/^rgba?\([^)]*\)$/);
  if (!color) return [value];
  const swatch = h('i', { className: 'swatch' });
  swatch.style.setProperty('--color', value);
  return [swatch, value];
}

function componentRows({ name, file, frames }, goTo) {
  return [
    ...row('컴포넌트', name),
    ...row('파일', file),
    ...row('쓰는 프레임', h('div', { className: 'frame-links' }, ...frames.map((frame) => button(frame, () => goTo(frame))))),
  ];
}

const TALK = '에이전트에게 “이거 더 크게”처럼 말하면';

// 이 화면의 그림에 아직 없거나 그리지 못한 요소다. 에이전트가 받는 선택은 그대로다.
export function showUnmeasured(root, address) {
  root.replaceChildren(addressRow(address), h('p', { className: 'hint', textContent: '이 요소가 있는 프레임을 아직 그리지 못했다. 에이전트는 이 주소를 받는다.' }));
}

// on = { select(path), goTo(frame) }. detail 이 null 이면 무엇을 하면 되는지 알린다.
export function showSelection(root, detail, on) {
  if (!detail) {
    root.replaceChildren(h('p', { className: 'hint', textContent: `프레임에서 요소를 클릭한다. 그다음 ${TALK} 그 요소를 고친다.` }));
    return;
  }
  const { address, crumbs: steps, component, frameFile, rect, text, style } = detail;
  root.replaceChildren(
    crumbs(steps, on.select),
    addressRow(address),
    h('p', { className: 'hint talk', textContent: `${TALK} 이 요소를 고친다.` }),
    h('dl', {},
      ...(component ? componentRows(component, on.goTo) : []),
      ...row('프레임 파일', frameFile),
      ...(rect ? [...row('크기', `${rect[2]} × ${rect[3]}`), ...row('위치', `x ${rect[0]}, y ${rect[1]}`)] : row('크기', '화면에 보이지 않는다')),
      ...(text ? row('글', text) : [])),
    ...(style.length ? [h('dl', { className: 'style' }, ...style.flatMap(([name, value]) => row(name, ...styleValue(value))))] : []),
  );
}

export function showChanges(root, rows, undo) {
  if (rows.length === 0) {
    root.replaceChildren(h('p', { className: 'hint', textContent: '아직 바뀐 것이 없다.' }));
    return;
  }
  root.replaceChildren(h('ol', { className: 'changes' }, ...rows.map(({ seq, note, files, who, undoable }) => h('li', {},
    h('div', { className: 'change-note', textContent: note }),
    h('div', { className: 'change-files', textContent: files }),
    h('div', { className: 'change-who' }, who, ...(undoable ? [button('되돌리기', (e) => { e.target.disabled = true; undo(seq); })] : [])),
  ))));
}
