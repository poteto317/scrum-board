/** jsdom has no showModal/close. Returns the function that puts the previous ones back. */
export function stubDialog(): () => void {
  const proto = HTMLDialogElement.prototype as { showModal?: () => void; close?: () => void };
  const { showModal, close } = proto;
  proto.showModal = function (this: HTMLDialogElement) {
    this.open = true;
  };
  proto.close = function (this: HTMLDialogElement) {
    this.open = false;
  };
  return () => {
    proto.showModal = showModal;
    proto.close = close;
  };
}
