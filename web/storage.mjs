// 객체는 기본값에 덮어 합친다. 나중에 더한 항목도 기본값을 갖는다.
export function parseStored(raw, fallback) {
  try {
    const value = JSON.parse(raw);
    if (value === null) return fallback;
    return typeof fallback === 'object' ? { ...fallback, ...value } : value;
  } catch {
    return fallback;
  }
}

// 브라우저 설정에 따라 localStorage 에 접근만 해도 예외가 난다.
export function stored(key, fallback) {
  try {
    return parseStored(localStorage.getItem(key), fallback);
  } catch {
    return fallback;
  }
}

export function store(key, value) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {}
}
