// 스타일의 원문을 훑는다. 브라우저의 CSS 파서는 틀린 것을 조용히 버리므로 원문에서 찾는다. DOM 을 쓰지 않는다.

const STRING = `"((?:\\\\[\\s\\S]|[^"\\\\\\n])*)"|'((?:\\\\[\\s\\S]|[^'\\\\\\n])*)'`;
const LEXEME = new RegExp(`/\\*[\\s\\S]*?(?:\\*/|$)|(?<![\\w-])url\\(\\s*(?:${STRING}|([^"')]*))\\s*\\)|${STRING}`, 'gi');

// bare 는 주석과 url() 을 빼고 글을 "순서" 로 바꾼 것이다. 글 안의 중괄호나 @import 를 스타일로 읽지 않게 한다.
function scan(css) {
  const urls = [];
  const strings = [];
  const bare = css.replace(/@namespace\b[^;{}]*;/gi, '').replace(LEXEME, (lexeme, double, single, plain, ...rest) => {
    if (lexeme.startsWith('/*')) return ' ';
    if (/^url/i.test(lexeme)) {
      urls.push((double ?? single ?? plain).trim());
      return ' ';
    }
    strings.push(rest[0] ?? rest[1]);
    return `"${strings.length - 1}"`;
  });
  return { bare, strings, urls };
}

// 스타일이 가리키는 주소. url() 이 먼저고, 글로 쓴 @import 와 image-set 의 주소가 뒤다.
export function cssAddresses(css) {
  const { bare, strings, urls } = scan(css);
  const imports = [...bare.matchAll(/@import\s*"(\d+)"/gi)];
  const images = [...bare.matchAll(/image-set\(([^;{}]*)/gi)].flatMap(([, set]) => [...set.replace(/type\(\s*"\d+"\s*\)/gi, '').matchAll(/"(\d+)"/g)]);
  return [...urls, ...[...imports, ...images].map(([, i]) => strings[i])];
}

// unclosed 는 닫지 않은 { 의 수, stray 는 짝이 없는 } 의 수다.
export function unmatchedBraces(css) {
  let unclosed = 0;
  let stray = 0;
  for (const [brace] of scan(css).bare.matchAll(/[{}]/g)) {
    if (brace === '{') unclosed += 1;
    else if (unclosed) unclosed -= 1;
    else stray += 1;
  }
  return { unclosed, stray };
}
