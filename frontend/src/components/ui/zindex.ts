// Monotonic stacking order: whatever opens later sits on top. Modals, popovers
// and toasts all draw their z-index from here so nesting just works.
let z = 1000;

export function nextZ(): number {
  z += 1;
  return z;
}

// Toasts should always float above open dialogs.
export const Z_TOAST = 9000;
