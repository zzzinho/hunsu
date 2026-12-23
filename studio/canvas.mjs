// 프로젝트를 읽어 프레임을 놓고, 바뀌면 달라진 프레임만 다시 그린다. 가리킨 요소와 그린 결과를 서버에 알린다.
import { addressOf, frameOf, pathOf } from './address.mjs';
import { canvasScale, distinctProblems, frameInfo, framesToReport, oneAtATime } from './canvas-logic.mjs';
import { frameFile, renderInput, sameInput } from './contract.mjs';
import { FrameView } from './frame-view.mjs';
import { changeRows, selectionDetail } from './panel-logic.mjs';
import { showChanges, showSelection, showUnmeasured } from './panel.mjs';
import { readProject } from './project.mjs';
import { SharedSelection, isGone } from './selection.mjs';
import { getChanges, postRender, postUndo, putSelection, serverAnswered, watchChanges } from './server.mjs';

const RETRY_MS = 2000;

const $ = (s) => document.querySelector(s);
const canvas = $('#canvas');

const views = new Map();
let project = { tokens: '', components: new Map(), frames: new Map() };
let projectProblems = [];
let drawnSeq = null;
const selection = new SharedSelection();

// 알림은 일마다 하나다. 그 일이 다시 되면 그 알림만 지운다.
const notices = { read: '', report: '', selection: '', changes: '', undo: '' };
function notice(job, text) {
  notices[job] = text;
  $('#notice').textContent = Object.values(notices).filter(Boolean).join(' · ');
}

// ── 문제

// 형식 검사와 그 컴포넌트를 쓰는 프레임마다 같은 문제를 알릴 수 있다.
const allProblems = () => distinctProblems([...projectProblems, ...[...views.values()].flatMap((v) => v.problems)], location.href);

function showProblems() {
  const problems = allProblems();
  const list = $('#problems');
  list.hidden = problems.length === 0;
  list.replaceChildren(...problems.map(({ file, message }) => Object.assign(document.createElement('li'), { textContent: `${file}: ${message}` })));
}

// ── 프레임

function fit() {
  const style = getComputedStyle(canvas);
  const available = canvas.clientWidth - 2 * parseFloat(style.getPropertyValue('--pad'));
  const widths = [...views.values()].flatMap((v) => (v.info ? [v.info.width] : []));
  canvas.style.setProperty('--scale', canvasScale(widths, parseFloat(style.getPropertyValue('--gap')), available));
}
new ResizeObserver(fit).observe(canvas);

// iframe 은 문서 안에서 옮기면 다시 열린다. 있던 카드는 두고 새 카드만 제자리에 끼운다.
function syncViews(names) {
  for (const [name, view] of views) {
    if (names.includes(name)) continue;
    view.remove();
    views.delete(name);
  }
  let next = null;
  for (const name of names.toReversed()) {
    if (!views.has(name)) {
      const view = new FrameView({ pick: (path) => select(addressOf(name, path)), clear: () => select(''), problems: lateProblems });
      views.set(name, view);
      canvas.insertBefore(view.element, next);
    }
    next = views.get(name).element;
  }
}

function frameAttrs(frame) {
  return { name: frame.getAttribute('name'), width: frame.getAttribute('width'), height: frame.getAttribute('height') };
}

async function drawFrame(name, frame) {
  const view = views.get(name);
  const fail = (message) => {
    view.fail(frameFile(name), message);
    unreported.add(name);
  };
  if (!frame) return fail('프레임 파일을 읽지 못했다. 위의 문제 목록을 본다');
  let info;
  try {
    info = frameInfo(frameAttrs(frame), name);
  } catch (e) {
    fail(e.message);
    projectProblems.push({ file: frameFile(name), message: e.message });
    return;
  }
  const input = renderInput(project, name);
  if (view.input && sameInput(view.input, input)) return;
  await view.draw(info, input);
  unreported.add(name);
}

const refresh = oneAtATime(async () => {
  let read;
  try {
    read = await readProject();
  } catch (e) {
    notice('read', `프로젝트를 불러오지 못했다 (${e.message}). 다시 읽는 중…`);
    setTimeout(refresh, RETRY_MS);
    return;
  }
  project = read.project;
  projectProblems = read.problems;
  syncViews(read.names);
  fit();
  await Promise.all(read.names.map((name) => drawFrame(name, read.frames.get(name))));
  fit();
  framesToReport({ from: drawnSeq, to: read.seq }, [...unreported], read.names).forEach((name) => unreported.add(name));
  drawnSeq = read.seq;
  notice('read', '');
  notice('undo', '');
  $('#status').textContent = `프레임 ${read.names.length}개 · 컴포넌트 ${project.components.size}개${read.names.length ? '' : ' · frames/ 에 프레임이 없다'}`;
  showProblems();
  keepSelection();
  report();
  refreshChanges();
});

// ── 그린 결과

const unreported = new Set();

// 그리지 못한 프레임은 null 이다. 화면에 남은 앞의 그림은 지금 파일의 것이 아니다.
const measured = ({ drawn, info, nodes }) => (drawn ? { width: info.width, height: info.height, nodes: nodes.map(({ parent, ...node }) => node) } : null);

const report = oneAtATime(async () => {
  const names = [...unreported].filter((name) => views.has(name));
  unreported.clear();
  try {
    await postRender({ seq: drawnSeq, problems: allProblems(), frames: Object.fromEntries(names.map((name) => [name, measured(views.get(name))])) });
    notice('report', '');
  } catch (e) {
    names.forEach((name) => unreported.add(name));
    notice('report', `그린 결과를 서버에 알리지 못했다 (${e.message})`);
  }
});

function lateProblems() {
  showProblems();
  if (drawnSeq !== null) report();
}

// ── 가리키기

let retry = 0;
const tellSelection = oneAtATime(async () => {
  clearTimeout(retry);
  for (let request = selection.next(); request; request = selection.next()) {
    try {
      await putSelection(request);
      selection.answered(request);
      notice('selection', '');
    } catch (e) {
      notice('selection', `가리킨 요소를 서버에 알리지 못했다 (${e.message})`);
      if (!serverAnswered(e)) {
        retry = setTimeout(tellSelection, RETRY_MS);
        return;
      }
      selection.rejected(request);
    }
    showSelected();
  }
});

const detailOf = (address) => {
  const view = views.get(frameOf(address));
  return view?.drawn ? selectionDetail(address, view, project) : null;
};

function goTo(name) {
  const { element } = views.get(name);
  element.scrollIntoView({ behavior: 'smooth', block: 'nearest', inline: 'nearest' });
  element.animate([{ outline: '2px solid #0969da', outlineOffset: '6px' }, { outline: '2px solid transparent', outlineOffset: '6px' }], 900);
}

function showSelected() {
  const { address } = selection;
  const detail = address ? detailOf(address) : null;
  for (const [name, view] of views) view.mark(detail && name === frameOf(address) ? pathOf(address) : null);
  if (address && !detail) showUnmeasured($('#selection'), address);
  else showSelection($('#selection'), detail, { select: (path) => select(addressOf(frameOf(address), path)), goTo });
}

function select(address) {
  if (address === selection.address) return;
  selection.pick(address);
  showSelected();
  tellSelection();
}

// 다시 그린 뒤에도 같은 주소를 가리킨다. 그 요소가 없어졌으면 해제한다.
function keepSelection() {
  const { address } = selection;
  if (address && isGone(address, views.get(frameOf(address)))) {
    selection.gone();
    tellSelection();
  }
  showSelected();
}

canvas.addEventListener('click', (e) => { if (!e.target.closest('.frame-box')) select(''); });
addEventListener('keydown', (e) => { if (e.key === 'Escape') select(''); });

// ── 바뀐 기록

const refreshChanges = oneAtATime(async () => {
  try {
    showChanges($('#changes'), changeRows(await getChanges()), undo);
    notice('changes', '');
  } catch (e) {
    notice('changes', `바뀐 기록을 읽지 못했다 (${e.message})`);
  }
});

async function undo(seq) {
  try {
    await postUndo(seq);
  } catch (e) {
    notice('undo', e.status === 409 ? '그사이 다른 것이 바뀌어 되돌리지 않았다' : `되돌리지 못했다 (${e.message})`);
    refreshChanges();
  }
}

// ── 서버의 변화

watchChanges({
  changed(server, reconnected) {
    $('#connection').hidden = true;
    selection.hear(server.selection, reconnected);
    tellSelection();
    // 서버가 다시 시작했으면 잰 값을 잃었고, 멈춘 수정을 돌리느라 seq 가 같아도 파일이 다를 수 있다.
    if (reconnected) views.forEach((view, name) => unreported.add(name));
    if (reconnected || server.seq !== drawnSeq) refresh();
    else keepSelection();
  },
  lost() { $('#connection').hidden = false; },
});

showSelected();
refresh();
