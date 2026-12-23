// 프로젝트를 읽는다: 목록, 원문, 해석, 형식 검사. 읽지 못한 파일은 빼고 problems 에 적는다.
import { componentFile, frameFile } from './contract.mjs';
import { checkFormat } from './format-check.mjs';
import { getIndex, getProjectFile, serverAnswered } from './server.mjs';
import { parseComponent, parseFrame, treeOf } from './source.mjs';

// 읽는 도중 서버에 닿지 못하면 거부한다. 읽다 만 것을 그 판으로 치지 않는다.
// { seq, names: 프레임 이름 전부, project: contract.mjs 의 renderInput 이 읽는 원문, frames: Map<이름, hunsu-frame 요소>, problems }
export async function readProject() {
  const index = await getIndex();
  const problems = [];
  const failed = (file) => (e) => { problems.push({ file, message: e.message }); };

  const readAll = async (names, file) => {
    const texts = await Promise.all(names.map((name) => getProjectFile(file(name)).catch((e) => {
      if (!serverAnswered(e)) throw e;
      failed(file(name))(e);
    })));
    return new Map(names.map((name, i) => [name, texts[i]]).filter(([, text]) => text !== undefined));
  };
  const parseAll = (texts, file, parse) => new Map([...texts].flatMap(([name, src]) => {
    try {
      return [[name, parse(src)]];
    } catch (e) {
      failed(file(name))(e);
      return [];
    }
  }));

  const [tokenFiles, components, frames] = await Promise.all([
    readAll(index.tokens ? ['tokens.css'] : [], (path) => path),
    readAll(index.components, componentFile),
    readAll(index.frames, frameFile),
  ]);
  const tokens = tokenFiles.get('tokens.css') ?? '';
  const parsedComponents = parseAll(components, componentFile, (src) => {
    const { template, ...rest } = parseComponent(src);
    return { ...rest, tree: treeOf(template) };
  });
  const parsedFrames = parseAll(frames, frameFile, parseFrame);
  problems.push(...checkFormat({
    tokens,
    components: parsedComponents,
    unreadable: index.components.filter((name) => !parsedComponents.has(name)),
    frames: new Map([...parsedFrames].map(([name, { frame, counts }]) => [name, { tree: treeOf(frame), counts }])),
  }));
  return { seq: index.seq, names: index.frames, project: { tokens, components, frames }, frames: new Map([...parsedFrames].map(([name, { frame }]) => [name, frame])), problems };
}
