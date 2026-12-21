// 캔버스와 프레임 렌더러 사이의 약속. 캔버스(canvas.mjs)는 도구 문서에, 렌더러(frame.mjs)는 프레임마다 연 iframe 문서에 있다.
// 둘은 같은 출처의 다른 문서라 postMessage 로 아래 메시지만 주고받는다.
//
//   렌더러 → 캔버스  { type: READY }                           문서가 열렸고 그릴 수 있다
//   캔버스 → 렌더러  { type: RENDER, input: RenderInput }
//   렌더러 → 캔버스  { type: RENDERED, output: RenderOutput }   그린 직후 한 번
//   렌더러 → 캔버스  { type: PROBLEMS, problems: [Problem] }    그린 뒤에 찾은 문제(막은 스크립트, 늦게 난 예외)
//
//   RenderInput  = { frame: { file, src }, tokens: string, components: [{ name, src }] }
//   RenderOutput = { problems: [Problem] }
//   Problem      = { file, message }   file 은 문제가 난 프로젝트 파일의 경로다 (frames/home.html)
//
// 프로젝트 파일은 캔버스가 한 번 읽어 모든 렌더러에 나눠 준다. 렌더러는 서버에 프로젝트 파일을 묻지 않는다.

export const READY = 'hunsu:ready';
export const RENDER = 'hunsu:render';
export const RENDERED = 'hunsu:rendered';
export const PROBLEMS = 'hunsu:problems';

export const componentFile = (name) => `components/${name}.html`;
export const frameFile = (name) => `frames/${name}.html`;

// project = { tokens: string, components: Map<이름, 원문>, frames: Map<이름, 원문> }
export function renderInput(project, frame) {
  return {
    frame: { file: frameFile(frame), src: project.frames.get(frame) },
    tokens: project.tokens,
    components: [...project.components].map(([name, src]) => ({ name, src })),
  };
}
