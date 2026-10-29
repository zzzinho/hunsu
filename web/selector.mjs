const MAX_CLASSES = 2;

// CSS.escape 처럼 첫 숫자(- 뒤의 숫자 포함)는 \3X 꼴 코드로 쓴다. 그대로 두면 querySelector 가 SyntaxError 를 낸다.
const escapeIdent = (name) => name
  .replace(/[^\w-]/g, '\\$&')
  .replace(/^(-?)(\d)/, (match, dash, digit) => `${dash}\\3${digit} `);

function step(node) {
  let part = node.tagName.toLowerCase();
  const classes = [...node.classList].slice(0, MAX_CLASSES);
  if (classes.length) part += `.${classes.map(escapeIdent).join('.')}`;
  const sameTag = [...node.parentElement.children].filter((sibling) => sibling.tagName === node.tagName);
  if (sameTag.length > 1) part += `:nth-of-type(${sameTag.indexOf(node) + 1})`;
  return part;
}

export function selectorFor(element) {
  const parts = [];
  for (let node = element; node.tagName !== 'BODY'; node = node.parentElement) {
    if (node.id) {
      parts.unshift(`#${escapeIdent(node.id)}`);
      break;
    }
    parts.unshift(step(node));
  }
  return parts.join(' > ') || 'body';
}
