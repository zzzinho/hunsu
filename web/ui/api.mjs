import { errorMessage } from '../i18n.mjs';
import { t } from './lang.mjs';

const fileURL = (path) => `/api/file?path=${encodeURIComponent(path)}`;

export async function request(url, options) {
  const res = await fetch(url, options);
  if (!res.ok) throw Object.assign(new Error(errorMessage(await res.text(), t)), { status: res.status });
  return res;
}

export async function readFile(path) {
  const res = await request(fileURL(path));
  return { text: await res.text(), tag: res.headers.get('ETag') };
}

// tag 를 주면 그 뒤로 파일이 바뀌었을 때 412 로 거부된다. 새 태그를 돌려준다.
export async function writeFile(path, text, tag) {
  const res = await request(fileURL(path), { method: 'PUT', body: text, headers: tag ? { 'If-Match': tag } : {} });
  return res.headers.get('ETag');
}

export async function createFile(path) {
  await request(fileURL(path), { method: 'POST' });
}
