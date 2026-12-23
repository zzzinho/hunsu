import { test } from 'node:test';
import assert from 'node:assert/strict';
import { serverAnswered } from './server.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

test('serverAnswered: 서버의 답인가, 닿지 못한 것인가', (t) => table(t, [
  ['없는 파일이라는 답은 서버의 답이다', 404, true],
  ['서버 안의 오류도 서버의 답이다', 500, true],
  ['연결이 끊기면 상태 코드가 없다', undefined, false],
  ['서버가 다시 뜨는 동안 앞의 게이트웨이가 대신 한 답은 서버의 답이 아니다', 503, false],
], (status, want) => assert.equal(serverAnswered({ status }), want)));
