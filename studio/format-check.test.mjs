import { test } from 'node:test';
import assert from 'node:assert/strict';
import { checkFormat } from './format-check.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const el = (tag, attrs = {}, children = [], text = '') => ({ tag, attrs, children, text });
const chip = { states: ['idle', 'mine'], props: { size: 'px' }, css: '', tree: el('template', {}, [el('slot', { name: 'icon' })]) };
const label = { states: [], props: {}, css: '', tree: el('template', {}, [el('slot')]) };
const frame = (...children) => ({ frames: new Map([['home', { tree: el('hunsu-frame', {}, children) }]]) });
const component = (over) => ({ components: new Map([['x-chip', chip], ['x-label', label], ['x-new', { ...label, ...over }]]) });

test('checkFormat', (t) => table(t, [
  ['선언한 상태, 정의한 토큰, 있는 slot 을 쓰면 문제가 없다',
    { tokens: ':root { --gap: 8px; }', ...frame(el('x-chip', { 'data-i': 'a', state: 'mine', style: 'margin: var(--gap)' }, [el('b', { slot: 'icon' })])) }, []],

  ['프레임이 선언되지 않은 상태를 쓰면 쓸 수 있는 상태를 알린다', frame(el('x-chip', { 'data-i': 'a', state: 'pressed' })),
    ['frames/home.html: <x-chip data-i="a"> 의 상태 "pressed" 는 선언되지 않았다. idle, mine 가운데 하나로 바꾸거나 components/x-chip.html 의 states 에 더한다']],
  ['상태가 없는 컴포넌트에 상태를 주면 선언할 곳을 알린다', frame(el('x-label', { state: 'on' })),
    ['frames/home.html: <x-label> 의 상태 "on" 는 선언되지 않았다. state 를 지우거나 components/x-label.html 의 states 에 더한다']],
  ['컴포넌트의 스타일이 선언되지 않은 상태를 고르면 알린다', component({ states: ['on'], css: ':host([state="on"]) {} :host([state=off]) .a {}' }),
    ['components/x-new.html: 스타일의 :host([state="off"]) 는 선언되지 않은 상태다. states 에 "off" 를 더하거나 선택자를 고친다']],

  ['어디에도 없는 토큰은 한 번만 알린다', { tokens: ':root { --gap: 8px; }', ...component({ css: '.a { gap: var(--gap); color: var(--inkk); } .b { color: var( --inkk ); }' }) },
    ['components/x-new.html: 정의되지 않은 토큰 --inkk. tokens.css 에 더하거나 이름을 고친다']],
  ['컴포넌트가 스스로 정한 변수, 선언한 속성, 대체값이 있는 변수는 문제가 아니다',
    component({ props: { remain: '%' }, css: ':host{--own:1px} .a { left: var(--own); width: var(--remain); top: var(--none, 0px); }' }), []],
  ['글의 홑따옴표는 뒤의 토큰을 가리지 않는다', component({ tree: el('template', {}, [el('b', { title: "it's" }), el('path', { fill: 'var(--ink)' }), el('b', { title: "it's" })]) }),
    ['components/x-new.html: 정의되지 않은 토큰 --ink. tokens.css 에 더하거나 이름을 고친다']],
  ['주석과 글 안의 var() 는 토큰을 쓰는 것이 아니다', component({ css: '/* var(--old) */ .a::before { content: "var(--text)"; }' }), []],
  ['템플릿의 style 속성과 그림 속성에서도 찾는다', component({ tree: el('template', {}, [el('path', { fill: 'var(--ink)' })]) }),
    ['components/x-new.html: 정의되지 않은 토큰 --ink. tokens.css 에 더하거나 이름을 고친다']],
  ['tokens.css 가 없는 토큰을 가리키면 알린다', { tokens: ':root { --a: var(--b); }' },
    ['tokens.css: 정의되지 않은 토큰 --b. tokens.css 에 더하거나 이름을 고친다']],

  ['같은 자리의 data-i 가 겹치면 주소와 함께 알린다', frame(el('x-label', { 'data-i': 'post' }, [el('b', { 'data-i': 'a' }), el('i', { 'data-i': 'a' })])),
    ['frames/home.html: data-i "a" 가 겹친다 (주소 post/a 가 2개). 서로 다른 이름을 준다']],
  ['부모가 다르면 같은 data-i 를 써도 주소가 다르다', frame(el('div', { 'data-i': 'p' }, [el('b', { 'data-i': 'a' })]), el('div', { 'data-i': 'q' }, [el('b', { 'data-i': 'a' })])), []],
  ['한 컴포넌트에서 data-node 가 겹치면 중첩과 상관없이 알린다', component({ tree: el('template', {}, [el('div', { 'data-node': 'a' }, [el('b', { 'data-node': 'a' })])]) }),
    ['components/x-new.html: data-node "a" 가 2개다. 컴포넌트 안에서 서로 다른 이름을 준다']],

  ['없는 slot 에 넣은 자식은 화면에 나오지 않는다고 알린다', frame(el('x-chip', {}, [el('b', { 'data-i': 'k', slot: 'icons' })])),
    ['frames/home.html: <b data-i="k"> 가 화면에 나오지 않는다. <x-chip> 에 slot "icons" 이 없다. 있는 slot: icon']],
  ['기본 slot 이 없는 컴포넌트에 넣은 자식과 글도 알린다', frame(el('x-chip', { 'data-i': 'c' }, [el('b')], '저장')),
    ['frames/home.html: <b> 가 화면에 나오지 않는다. <x-chip> 에 이름 없는 slot 이 없다. 있는 slot: icon',
      'frames/home.html: <x-chip data-i="c"> 안의 글 "저장" 이 화면에 나오지 않는다. <x-chip> 에 이름 없는 slot 이 없다. 있는 slot: icon']],

  ['주소가 될 수 없는 이름을 알린다', { ...frame(el('b', { 'data-i': '내 칩' })), ...component({ tree: el('template', {}, [el('b', { 'data-node': 'a/b' })]) }) },
    ['components/x-new.html: data-node "a/b" 는 주소가 될 수 없다. 영문자·숫자·_·- 로 64자까지 쓴다',
      'frames/home.html: data-i "내 칩" 는 주소가 될 수 없다. 영문자·숫자·_·- 로 64자까지 쓴다']],
  ['스크립트는 실행하지 않는다고 알린다', frame(el('script'), el('div', {}, [el('script')])), ['frames/home.html: 스크립트는 실행하지 않는다 (<script> 2개). 지운다']],
  ['도구 화면을 띄우거나 문서를 바꾸는 태그는 그리지 않는다고 알린다', component({ tree: el('template', {}, [el('iframe', { src: '/' }), el('meta', {}), el('div', {}, [el('iframe')])]) }),
    ['components/x-new.html: <iframe> 은 그리지 않는다 (2개). 지운다', 'components/x-new.html: <meta> 은 그리지 않는다 (1개). 지운다']],
  ['이벤트 핸들러와 javascript: 주소도 실행하지 않는다고 알린다', frame(el('b', { 'data-i': 'a', onclick: 'x()', online: '' }), el('a', { href: ' JavaScript:x()' })),
    ['frames/home.html: <b data-i="a"> 의 onclick 속성은 실행하지 않는다. 지운다', 'frames/home.html: <a> 의 href 속성은 실행하지 않는다. 지운다']],
  ['불러오지 않는 자원은 주소와 함께 한 번만 알린다', { tokens: ':root { --bg: url(bg.png); }', ...component({ css: '.a { background: url("https://x.test/a.png"); } .b { background: url(https://x.test/a.png); }' }), ...frame(el('img', { src: 'images/a.png' })) },
    ['tokens.css: 자원 bg.png 를 불러오지 않는다. 그림은 인라인 SVG 나 data: 로 넣는다', 'components/x-new.html: 자원 https://x.test/a.png 를 불러오지 않는다. 그림은 인라인 SVG 나 data: 로 넣는다',
      'frames/home.html: 자원 images/a.png 를 불러오지 않는다. 그림은 인라인 SVG 나 data: 로 넣는다']],
  ['하나만 읽는 태그가 여럿이면 나머지는 버린다고 알린다', { ...component({ counts: { template: 1, style: 2 } }), frames: new Map([['home', { tree: el('hunsu-frame'), counts: { 'hunsu-frame': 3 } }]]) },
    ['components/x-new.html: <style> 이 2개다. 첫 번째만 쓰므로 하나로 합친다', 'frames/home.html: <hunsu-frame> 이 3개다. 첫 번째만 쓰므로 하나로 합친다']],
  ['닫지 않은 중괄호를 알린다', { tokens: ':root { --a: 1px;', ...component({ css: ':host { color: red; .a { top: 0; }' }) },
    ['tokens.css: 스타일의 중괄호가 맞지 않는다. 닫지 않은 { 가 1개다', 'components/x-new.html: 스타일의 중괄호가 맞지 않는다. 닫지 않은 { 가 1개다']],
  ['짝이 없는 닫는 중괄호는 뒤에 여는 것이 있어도 알린다', component({ css: '.a } .b {' }),
    ['components/x-new.html: 스타일의 중괄호가 맞지 않는다. 닫지 않은 { 가 1개, 짝이 없는 } 가 1개다']],
  ['주석과 글 안의 중괄호는 세지 않는다', component({ css: '/* } */ .a::before { content: "}"; }' }), []],
  ['없는 컴포넌트는 그 태그를 쓴 파일의 문제로 한 번만 알린다', { ...component({ tree: el('template', {}, [el('x-none'), el('x-none')]) }), ...frame(el('x-new')) },
    ['components/x-new.html: 정의되지 않은 컴포넌트 <x-none>. components/x-none.html 을 만들거나 이름을 고친다']],
  ['파일은 있지만 읽지 못한 컴포넌트를 쓰는 곳은 검사하지 않는다', { unreadable: ['x-broken'], ...frame(el('x-broken', { state: 'on' }, [el('b')])) }, []],
], (over, want) => {
  const project = { tokens: '', unreadable: [], components: new Map([['x-chip', chip], ['x-label', label]]), frames: new Map(), ...over };
  assert.deepEqual(checkFormat(project).map((p) => `${p.file}: ${p.message}`), want);
}));
