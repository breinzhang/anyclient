import { onBeforeUnmount, ref } from "vue";

/**
 * Persists a resizable left-sidebar width in localStorage and handles pointer dragging.
 */
export function useSplitWidth(storageKey: string, defaultWidth = 300, min = 200, max = 640) {
  const key = `anyclient.sidebar.${storageKey}`;

  function clamp(w: number): number {
    const viewportCap = typeof window !== "undefined" ? Math.max(min, window.innerWidth - 460) : max;
    return Math.round(Math.max(min, Math.min(max, viewportCap, w)));
  }

  function loadInitial(): number {
    const raw = localStorage.getItem(key);
    const parsed = raw ? Number(raw) : NaN;
    return Number.isFinite(parsed) && parsed > 0 ? clamp(parsed) : defaultWidth;
  }

  const width = ref(loadInitial());
  const dragging = ref(false);

  let startX = 0;
  let startWidth = 0;
  let activeEl: HTMLElement | null = null;

  function onPointerMove(e: PointerEvent) {
    if (!dragging.value) return;
    width.value = clamp(startWidth + (e.clientX - startX));
  }

  function stopDrag(e?: PointerEvent) {
    if (!dragging.value) return;
    dragging.value = false;
    if (e && activeEl?.hasPointerCapture(e.pointerId)) {
      activeEl.releasePointerCapture(e.pointerId);
    }
    activeEl = null;
    window.removeEventListener("pointermove", onPointerMove);
    window.removeEventListener("pointerup", stopDrag);
    window.removeEventListener("pointercancel", stopDrag);
    localStorage.setItem(key, String(width.value));
  }

  function onResizeStart(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    dragging.value = true;
    startX = e.clientX;
    startWidth = width.value;
    activeEl = e.currentTarget as HTMLElement | null;
    activeEl?.setPointerCapture(e.pointerId);
    window.addEventListener("pointermove", onPointerMove);
    window.addEventListener("pointerup", stopDrag);
    window.addEventListener("pointercancel", stopDrag);
  }

  function resetWidth() {
    width.value = clamp(defaultWidth);
    localStorage.setItem(key, String(width.value));
  }

  onBeforeUnmount(() => stopDrag());

  return { width, dragging, onResizeStart, resetWidth };
}
