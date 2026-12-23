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

export function distinctProblems(problems) {
  return [...new Map(problems.map((p) => [`${p.file}: ${p.message}`, p])).values()];
}

// 되풀이해 부를 수 있는 일을 한 번에 하나만 한다. 하는 동안 온 요청은 끝난 뒤 한 번으로 합친다.
export function oneAtATime(run) {
  let wanted = false;
  let running = false;
  return async () => {
    wanted = true;
    if (running) return;
    running = true;
    try {
      while (wanted) {
        wanted = false;
        await run();
      }
    } finally {
      running = false;
    }
  };
}
