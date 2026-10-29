const DESIGN_CSS = 'design.css';

const modes = { html: 'htmlmixed', css: 'css', md: 'markdown' };

const isPage = (path) => path.endsWith('.html');

export const modeOf = (path) => modes[path.split('.').pop()] ?? null;

export const pageFileName = (name) => {
  const trimmed = name.trim();
  return isPage(trimmed) ? trimmed : `${trimmed}.html`;
};

// 렌더 iframe 안에서 링크로 이동했을 때 어느 페이지인지 알아낸다.
export function pageFromPath(pathname) {
  const match = /^\/p\/([^/]+)$/.exec(pathname);
  if (!match) return null;
  try {
    const name = decodeURIComponent(match[1]);
    return isPage(name) ? name : null;
  } catch {
    return null;
  }
}

export const openFile = (state, path) => ({ open: path, preview: isPage(path) ? path : state.preview });

export const watchList = ({ open, preview }) => [...new Set([open, preview, DESIGN_CSS].filter(Boolean))];

export const reactionTo = (changed, state, dirty) => ({
  preview: changed === state.preview || changed === DESIGN_CSS,
  editor: changed === state.open && !dirty,
  conflict: changed === state.open && dirty,
});

// 파일 목록이 바뀐 뒤 할 일. 열린 파일과 렌더 중인 페이지가 남아 있으면 null.
export function listReaction({ open, preview }, { pages, files }) {
  const previewGone = preview && !pages.includes(preview);
  if (open && files.includes(open) && !previewGone) return null;
  return pages.length ? ['open', pages[0]] : ['close'];
}

// 렌더 화면 안에서 링크로 다른 페이지에 가면 그 페이지를 연다. 디자인 밖으로 나가면 보던 페이지로 돌아온다.
export function followAction(preview, pathname) {
  if (!preview) return null;
  const page = pageFromPath(pathname);
  if (page === preview) return null;
  return page ? ['open', page] : ['back'];
}
