import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseStored } from './storage.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const panels = { files: true, source: true };

test('parseStored', (t) => table(t, [
  ['저장된 값을 읽는다', '1.5', 1, 1.5],
  ['저장된 값이 없으면 기본값을 쓴다', null, 1, 1],
  ['깨진 값은 기본값을 쓴다', '{', 1, 1],
  ['객체는 기본값에 저장된 값을 덮어 합친다', '{"files":false}', panels, { files: false, source: true }],
], (raw, fallback, want) => assert.deepEqual(parseStored(raw, fallback), want)));
