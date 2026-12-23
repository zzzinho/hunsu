// 열린 화면이 모두 함께 보이는 선택. 원본은 서버의 것이고, 이 화면이 고른 것은 서버에 닿을 때까지 이 화면이 앞선다. DOM 을 쓰지 않는다.
import { pathOf } from './address.mjs';

// 요청 = { address, was? }   was 가 있으면 서버는 지금 선택이 그것일 때만 바꾼다.
export class SharedSelection {
  address = '';
  #server = '';
  // 서버가 아직 답하지 않은 요청과, 그 가운데 보내기 시작한 것.
  #wanted = null;
  #sent = null;
  // 요청이 있는 동안 서버에서 받은 마지막 선택. 서버는 요청 뒤의 선택도 늘 다시 알리므로 답이 온 뒤 이것을 따른다.
  #heard = null;

  pick(address) { this.#want({ address }); }

  // 가리킨 요소가 그림에서 사라졌다. 다른 화면이 그사이 고른 것은 지우지 않는다.
  gone() {
    const unsent = this.#wanted && this.#wanted !== this.#sent;
    this.#want(unsent ? { address: '' } : { address: '', was: this.address });
  }

  hear(address, reconnected) {
    this.#server = address;
    if (this.#wanted) this.#heard = address;
    // 서버가 다시 시작하면 선택을 잃는다.
    else if (reconnected && this.address && !address) this.#want({ address: this.address, was: '' });
    else this.address = address;
  }

  // 보낼 요청. 답을 받지 못했으면 같은 것을 다시 준다.
  next() {
    this.#sent = this.#wanted;
    // 조건 없는 요청은 앞서 받은 선택을 덮는다.
    if (this.#wanted && this.#wanted.was === undefined) this.#heard = null;
    return this.#wanted;
  }

  answered(request) { this.#settle(request, this.#heard ?? this.address); }
  rejected(request) { this.#settle(request, this.#server); }

  #want(request) {
    this.address = request.address;
    this.#wanted = request;
    this.#heard = null;
  }

  #settle(request, address) {
    if (request !== this.#wanted) return;
    this.#wanted = null;
    this.address = address;
  }
}

// view 는 그 주소의 프레임이다. 프로젝트에 없으면 undefined 다. 그리지 못한 프레임의 요소는 사라졌는지 알 수 없다.
export const isGone = (address, view) => !view || (view.drawn && pathOf(address) !== '' && !view.nodes.some((n) => n.path === pathOf(address)));
