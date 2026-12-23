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

// 브라우저는 막은 주소를 알릴 때 #조각을 떼고, http 가 아니면 종류만 적는다.
function blockedAs(address, base) {
  if (!URL.canParse(address, base)) return address;
  const url = new URL(address, base);
  url.hash = '';
  return url.protocol.startsWith('http') ? url.href : url.protocol.slice(0, -1);
}

// 형식 검사의 문제는 막힐 주소를 blocks 에, 브라우저가 막아 알게 된 문제는 막은 주소를 blocked 에 갖는다. 같은 일이면 형식 검사의 것만 남긴다.
export function distinctProblems(problems, base) {
  const known = new Set(problems.filter((p) => p.blocks).map((p) => blockedAs(p.blocks, base)));
  const shown = problems.filter((p) => !p.blocked || !known.has(p.blocked));
  return [...new Map(shown.map(({ file, message }) => [`${file}: ${message}`, { file, message }])).values()];
}

// 서버는 받은 프레임을 앞의 보고에 더한다. 건너뛴 판은 다른 화면이 이미 알렸을 수 있어, 그 판의 값이 남지 않게 모두 알린다.
export const framesToReport = ({ from, to }, redrawn, all) => (from !== null && to === from + 1 ? redrawn : all);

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
