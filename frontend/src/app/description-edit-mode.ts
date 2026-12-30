import { DestroyRef, ElementRef, inject, signal, untracked } from '@angular/core';

/** フォーカスがここにある間は、エディターの外でも編集中とみなす。 */
const COMPANION_DIALOG = '.description-link-dialog';

/**
 * 説明を編集中かどうか。フォーカスが host の外へ出たら終える。
 * コンポーネントの injection context で作る。
 */
export class DescriptionEditMode {
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly editingState = signal(false);
  readonly editing = this.editingState.asReadonly();
  private pointerHeld = false;
  /** ポインターを離すのを待っている終了の判定。 */
  private checkOnRelease = false;
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    const listeners = new AbortController();
    const options = { capture: true, signal: listeners.signal };
    document.addEventListener('pointerdown', () => (this.pointerHeld = true), options);
    document.addEventListener('pointerup', () => this.onPointerRelease(), options);
    document.addEventListener('pointercancel', () => this.onPointerRelease(), options);
    inject(DestroyRef).onDestroy(() => {
      listeners.abort();
      this.cancelCheck();
    });
  }

  begin(): void {
    this.cancelCheck();
    this.editingState.set(true);
  }

  end(): void {
    this.cancelCheck();
    this.editingState.set(false);
  }

  /**
   * フォーカスが外にあれば編集を終える。判定は、移り先のフォーカスが決まる次のタスクで行う。
   * ポインターを押している間に高さが変わると、押したボタンに click が届かないので、離すまで待つ。
   */
  leaveIfUnfocused(): void {
    // effect からも呼ばれるので、編集の開始・終了で effect を再実行させない。
    if (!untracked(this.editingState)) return;
    this.cancelCheck();
    if (this.pointerHeld) {
      this.checkOnRelease = true;
      return;
    }
    this.timer = setTimeout(() => {
      if (!this.hasFocus()) this.end();
    });
  }

  private onPointerRelease(): void {
    this.pointerHeld = false;
    if (this.checkOnRelease) this.leaveIfUnfocused();
  }

  private cancelCheck(): void {
    clearTimeout(this.timer);
    this.checkOnRelease = false;
  }

  private hasFocus(): boolean {
    const active = document.activeElement;
    return !!active && (this.host.contains(active) || !!active.closest(COMPANION_DIALOG));
  }
}
