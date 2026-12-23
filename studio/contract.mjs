// 캔버스와 프레임 렌더러 사이의 약속. 캔버스(canvas.mjs)는 도구 문서에, 렌더러(frame.mjs)는 프레임마다 연 iframe 문서에 있다.
// 둘은 같은 출처의 다른 문서라 postMessage 로 아래 메시지만 주고받는다.
//
//   렌더러 → 캔버스  { type: READY }                           문서가 열렸고 그릴 수 있다
//   캔버스 → 렌더러  { type: RENDER, input: RenderInput, scroll: [Scroll] }
//   렌더러 → 캔버스  { type: RENDERED, output: RenderOutput }   그리고 잰 뒤 한 번
//   렌더러 → 캔버스  { type: PROBLEMS, problems: [Problem] }    그린 뒤에 찾은 문제(막은 스크립트, 늦게 난 예외)
//   렌더러 → 캔버스  { type: HOVER, path, rect }                마우스가 다른 요소 위로 갔다. 벗어나면 path 와 rect 가 null
//   렌더러 → 캔버스  { type: PICK, path }                       요소를 클릭했다
//   렌더러 → 캔버스  { type: CLEAR }                            프레임 안에서 Esc 를 눌렀다
//   캔버스 → 렌더러  { type: MARK, path }                       이 요소의 자리를 알려 달라. null 이면 그만
//   렌더러 → 캔버스  { type: MARKED, rect }                     MARK 를 받았을 때와 그 자리가 움직였을 때. 보이지 않으면 null
//   렌더러 → 캔버스  { type: SCROLLED, scroll: [Scroll] }       프레임 안의 요소를 스크롤했다
//
//   RenderInput  = { frame: { file, src }, tokens: string, components: [{ name, src }] }   components 는 그 프레임이 쓰는 것뿐이다
//   RenderOutput = { problems: [Problem], nodes: [Node] | null }   그리다 실패했으면 null
//   Node         = 서버에 알리는 node(path, component, rect, text, style, hidden)에 parent(이름 있는 부모의 path)를 더한 것
//   Problem      = { file, message, blocked? }   file 은 문제가 난 프로젝트 파일의 경로다 (frames/home.html)
//                  blocked 는 브라우저가 CSP 로 막은 주소다. 형식 검사가 이미 찾은 것인지 견준다
//   Scroll       = { path, left, top }
//   rect         = [x, y, 너비, 높이]   프레임의 왼쪽 위 기준, 축소하기 전의 CSS px
//   path         = 주소에서 "<프레임>:" 을 뺀 것. 프레임 자체는 ''
//
// 프로젝트 파일은 캔버스가 한 번 읽어 모든 렌더러에 나눠 준다. 렌더러는 서버에 프로젝트 파일을 묻지 않는다.
import { usedComponents } from './usage-logic.mjs';

export const READY = 'hunsu:ready';
export const RENDER = 'hunsu:render';
export const RENDERED = 'hunsu:rendered';
export const PROBLEMS = 'hunsu:problems';
export const HOVER = 'hunsu:hover';
export const PICK = 'hunsu:pick';
export const CLEAR = 'hunsu:clear';
export const MARK = 'hunsu:mark';
export const MARKED = 'hunsu:marked';
export const SCROLLED = 'hunsu:scrolled';

export const componentFile = (name) => `components/${name}.html`;
export const frameFile = (name) => `frames/${name}.html`;

// project = { tokens: string, components: Map<이름, 원문>, frames: Map<이름, 원문> }
export function renderInput(project, frame) {
  const src = project.frames.get(frame);
  const used = usedComponents(src, project.components);
  return {
    frame: { file: frameFile(frame), src },
    tokens: project.tokens,
    components: [...project.components].filter(([name]) => used.has(name)).map(([name, text]) => ({ name, src: text })),
  };
}

// 입력이 같으면 그림도 같다. 다시 그릴 프레임은 이것으로 가른다.
export const sameInput = (a, b) => JSON.stringify(a) === JSON.stringify(b);
