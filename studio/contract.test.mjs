import { test } from 'node:test';
import assert from 'node:assert/strict';
import { renderInput } from './contract.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

test('renderInput', (t) => table(t, [
  ['렌더러에 프레임 하나와 토큰, 모든 컴포넌트를 준다', {
    tokens: ':root{--a:1}',
    components: new Map([['app-button', '<template>b</template>'], ['text-label', '<template>t</template>']]),
    frames: new Map([['home', '<hunsu-frame></hunsu-frame>'], ['about', '<hunsu-frame></hunsu-frame>']]),
  }, 'home', {
    frame: { file: 'frames/home.html', src: '<hunsu-frame></hunsu-frame>' },
    tokens: ':root{--a:1}',
    components: [{ name: 'app-button', src: '<template>b</template>' }, { name: 'text-label', src: '<template>t</template>' }],
  }],
  ['읽지 못한 컴포넌트는 없는 것으로 준다', { tokens: '', components: new Map(), frames: new Map([['home', '']]) }, 'home', {
    frame: { file: 'frames/home.html', src: '' }, tokens: '', components: [],
  }],
], (project, frame, want) => assert.deepEqual(renderInput(project, frame), want)));
