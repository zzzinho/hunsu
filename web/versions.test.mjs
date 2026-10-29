import { test } from 'node:test';
import assert from 'node:assert/strict';
import { timeText, versionLabel } from './versions.mjs';
import { translator } from './i18n.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const now = new Date(2026, 9, 12, 18, 0);
const earlier = new Date(2026, 9, 3, 14, 30);
// 날짜 글자는 브라우저의 Intl 이 만든다. 여기서는 어떤 언어·형식을 고르는지만 본다.
const shortDate = (lang) => new Intl.DateTimeFormat(lang, { month: 'short', day: 'numeric' }).format(earlier);

test('timeText', (t) => table(t, [
  ['오늘 남긴 버전은 시각만 보인다', 'en', new Date(2026, 9, 12, 9, 5), 'Today 09:05'],
  ['다른 날 남긴 버전은 짧은 월·일 뒤에 시각을 보인다', 'en', earlier, `${shortDate('en')} 14:30`],
  ['날짜는 고른 언어로 보인다', 'ko', earlier, `${shortDate('ko')} 14:30`],
], (lang, date, want) => assert.equal(timeText(date, now, translator(lang)), want)));

const en = translator('en');

test('versionLabel', (t) => table(t, [
  ['요청 버전은 요청 내용을 이름으로 쓴다', { kind: 'request', text: '버튼 둥글게' }, '버튼 둥글게'],
  ['요청 전에 남긴 버전은 요청 전이라고 보인다', { kind: 'before-request' }, 'Before request'],
  ['직접 저장한 버전은 사용자가 저장했다고 보인다', { kind: 'saved' }, 'Saved by you'],
  ['복원하기 전에 남긴 버전은 복원 전이라고 보인다', { kind: 'before-restore' }, 'Before restore'],
  ['되돌리기 전에 남긴 버전은 되돌리기 전이라고 보인다', { kind: 'before-undo' }, 'Before undo'],
  ['복원한 버전은 복원한 번호를 함께 보인다', { kind: 'restore', ref: 3 }, 'Restored v3'],
  ['고르지 않은 비교안은 안 번호와 요청 내용을 보인다', { kind: 'variant', ref: 1, text: '둥글게' }, 'Take 1 · 둥글게'],
  ['고른 비교안은 고른 안 번호와 요청 내용을 보인다', { kind: 'chosen', ref: 2, text: '둥글게' }, 'Picked take 2 · 둥글게'],
  ['모르는 종류는 그 이름을 그대로 보인다', { kind: 'future-kind' }, 'future-kind'],
], (version, want) => assert.equal(versionLabel(version, en), want)));
