import { test } from 'node:test';
import assert from 'node:assert/strict';
import { resourceAddresses } from './resource-logic.mjs';

async function table(t, rows, check) {
  for (const [name, ...args] of rows) await t.test(name, () => check(...args));
}

const el = (tag, attrs = {}, children = [], text = '') => ({ tag, attrs, children, text });

test('resourceAddresses', (t) => {
  const css = (text) => ({ css: text });
  const tree = (...children) => ({ tree: el('template', {}, children) });
  return table(t, [
    ['data: 그림과 문서 안의 #조각은 불러오는 것이 아니다', { ...css('.a { background: url(data:image/png;base64,AA==); }'), ...tree(el('path', { fill: 'url(#g)' }), el('use', { href: '#icon' }), el('img', { src: 'data:image/svg+xml,<svg/>' })) }, []],
    ['따옴표가 있든 없든 url() 을 찾는다', css('.a { background: URL( a.png ), url("b c.png"), url(\'d.png\'); }'), ['a.png', 'b c.png', 'd.png']],
    ['@import 와 image-set 은 글로 쓴 주소도 찾는다', css('@import "a.css"; @import url(b.css); .a { background: image-set("c.png" 1x, "d.png" type("image/png") 2x); }'), ['b.css', 'a.css', 'c.png', 'd.png']],
    ['주석과 글 안의 url() 과 이름공간은 자원이 아니다', css('@namespace url(http://www.w3.org/2000/svg); /* url(a.png) */ .a::before { content: "url(b.png)"; }'), []],
    ['템플릿 안의 style 과 style 속성, 그림 속성도 본다', tree(el('style', {}, [], '.a { background: url(a.png); }'), el('b', { style: 'background: url(b.png)' }), el('path', { mask: 'url(c.svg#m)' })), ['a.png', 'b.png', 'c.svg#m']],
    ['그림과 영상의 주소를 본다', tree(el('img', { src: 'a.png', srcset: 'b.png 1x, data:image/png;base64,AA== 2x, c.png 3x' }), el('video', { src: '//x.test/d.mp4', poster: 'e.png' })), ['a.png', 'b.png', 'c.png', '//x.test/d.mp4', 'e.png']],
    ['SVG 의 href 를 본다', tree(el('image', { 'xlink:href': 'a.png' }), el('use', { href: 'b.svg#i' })), ['a.png', 'b.svg#i']],
    ['링크와 컴포넌트의 속성은 불러오지 않는다', tree(el('a', { href: 'https://x.test/' }), el('photo-card', { src: 'a.png', href: 'b' })), []],
    ['글이나 영상인 data: 는 브라우저가 막는다', css('@import url(data:text/css,b{});'), ['data:text/css,b{}']],
  ], (source, want) => assert.deepEqual(resourceAddresses({ css: '', tree: el('template'), ...source }), want));
});
