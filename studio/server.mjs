// 서버와 주고받는 것. 주소와 형식은 여기에만 있다.
const RETRY_MS = 2000;

async function request(path, options) {
  const r = await fetch(path, options);
  if (!r.ok) throw Object.assign(new Error(`${r.status} ${(await r.text()).trim()}`), { status: r.status });
  return r;
}

const send = (method, path, body) => request(path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });

export const putSelection = (request) => send('PUT', '/api/selection', request);
export const postRender = (report) => send('POST', '/api/render', report);
export const postUndo = (seq) => send('POST', '/api/undo', { seq });
export const getChanges = async () => (await request('/api/changes')).json();

export const getIndex = async () => (await request('/api/index')).json();
export const getProjectFile = async (path) => (await request('/project/' + path)).text();

// EventSource 는 서버가 오류로 답하면 다시 잇지 않는다. 그때는 새로 연다.
// changed({ seq, selection }, reconnected) 의 reconnected 는 끊겼다가 처음 받은 것인지다.
export function watchChanges({ changed, lost }) {
  let broken = false;
  const open = () => {
    const events = new EventSource('/api/events');
    events.addEventListener('change', (e) => {
      const reconnected = broken;
      broken = false;
      changed(JSON.parse(e.data), reconnected);
    });
    events.addEventListener('error', () => {
      broken = true;
      lost();
      if (events.readyState === EventSource.CLOSED) setTimeout(open, RETRY_MS);
    });
  };
  open();
}
