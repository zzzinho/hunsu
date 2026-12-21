// 캔버스의 판단. DOM 을 쓰지 않는다.

const MIN_SCALE = 0.5;

// 프레임 한 줄이 화면 너비에 들어오게 줄인다. 너무 작아지면 줄인 채로 줄을 바꾼다.
export function canvasScale(widths, gap, available) {
  if (widths.length === 0) return 1;
  const total = widths.reduce((a, b) => a + b, 0);
  const scale = (available - gap * (widths.length - 1)) / total;
  return Math.min(1, Math.max(MIN_SCALE, scale));
}

export function frameInfo({ name, width, height }, file) {
  const w = Number(width);
  const h = Number(height);
  if (!(Number.isFinite(w) && Number.isFinite(h) && w > 0 && h > 0)) {
    throw new Error(`프레임의 width·height 는 유한한 양수여야 한다 (width="${width ?? ''}" height="${height ?? ''}")`);
  }
  return { label: `${name || file} · ${w}×${h}`, width: w, height: h };
}

// 렌더러마다 모든 컴포넌트를 등록하므로 같은 컴포넌트 문제가 프레임 수만큼 온다.
export function problemLines(problems) {
  return [...new Set(problems.map(({ file, message }) => `${file}: ${message}`))];
}
