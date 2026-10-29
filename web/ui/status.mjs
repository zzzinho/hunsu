const status = document.querySelector('#status');

export function showStatus(text) {
  status.textContent = text;
}

// 알림은 사용자가 다음 일을 시작할 때 지운다. 백그라운드 요청이 방금 보인 오류를 지우지 않게.
export function userAction(run) {
  return (...args) => {
    showStatus('');
    return run(...args);
  };
}
