// 컴포넌트·프레임 파일을 화면에 그리기 위한 판단. DOM 을 쓰지 않는다.

export function parseMeta(text) {
  if (text == null) return { states: [], props: {} };
  let meta;
  try {
    meta = JSON.parse(text);
  } catch (e) {
    throw new Error(`메타 JSON 을 읽지 못했다: ${e.message}`);
  }
  const states = meta.states ?? [];
  if (!Array.isArray(states)) throw new Error('메타의 states 는 목록이어야 한다');
  return { states, props: meta.props ?? {} };
}

// 값이 null 인 변수는 지운다.
export function propStyles(props, attrs) {
  return Object.fromEntries(Object.entries(props).map(([name, unit]) => [`--${name}`, attrs[name] == null ? null : attrs[name] + unit]));
}

// 토큰은 프레임 shadow root 의 :host 에 두어 프레임 안에만 적용한다. 도구 화면에는 닿지 않는다.
export const scopeTokens = (css) => css.replaceAll(':root', ':host');

const MIN_SCALE = 0.5;

// 프레임 한 줄이 화면 너비에 들어오게 줄인다. 너무 작아지면 줄인 채로 줄을 바꾼다.
export function canvasScale(widths, gap, available) {
  if (widths.length === 0) return 1;
  const total = widths.reduce((a, b) => a + b, 0);
  const scale = (available - gap * (widths.length - 1)) / total;
  return Math.min(1, Math.max(MIN_SCALE, scale));
}

// custom element 이름에는 - 가 있고, HTML 의 내장 태그에는 없다.
export function undefinedTags(tags, isDefined) {
  return [...new Set(tags)].filter((tag) => tag.includes('-') && !isDefined(tag)).sort();
}

export function frameInfo({ name, width, height }, file) {
  const w = Number(width);
  const h = Number(height);
  if (!(w > 0 && h > 0)) throw new Error(`프레임의 width·height 는 양수여야 한다 (width="${width ?? ''}" height="${height ?? ''}")`);
  return { label: `${name || file} · ${w}×${h}`, width: w, height: h };
}
