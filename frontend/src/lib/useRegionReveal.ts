import { onBeforeUnmount, ref } from "vue";

/**
 * Reveals intent-gated controls while the user is actively scrolling a region,
 * keeping them hidden at rest until hovered, focused, or scrolled.
 */
export function useRegionReveal(durationMs = 1200) {
  const active = ref(false);
  let timer: ReturnType<typeof setTimeout> | undefined;

  function onScroll() {
    active.value = true;
    clearTimeout(timer);
    timer = setTimeout(() => {
      active.value = false;
      timer = undefined;
    }, durationMs);
  }

  onBeforeUnmount(() => {
    clearTimeout(timer);
    timer = undefined;
  });

  return { active, onScroll };
}
