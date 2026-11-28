<script setup lang="ts">
import { nextTick, onBeforeUnmount, reactive, ref, watch } from "vue";
import { nextZ } from "./zindex";

// Floating panel pinned to an anchor element. Handles placement, viewport
// flipping, outside-press, Escape and focus-out dismissal; content is a slot.
const props = withDefaults(
  defineProps<{
    open: boolean;
    anchor: HTMLElement | null;
    placement?: "bottom-start" | "bottom-end";
    gap?: number;
    /** Never render narrower than the anchor (select-style lists). */
    matchWidth?: boolean;
  }>(),
  { placement: "bottom-start", gap: 8, matchWidth: false }
);

const emit = defineEmits<{
  (e: "update:open", v: boolean): void;
  (e: "dismiss", reason: "press" | "escape" | "focus"): void;
  /** Fired once the panel is positioned and visible — the first moment its content can take focus. */
  (e: "placed"): void;
}>();

const VIEWPORT_PAD = 8;

const el = ref<HTMLElement | null>(null);
const pos = reactive({ left: 0, top: 0, minWidth: 0, zIndex: 0, ready: false });

function place() {
  const a = props.anchor;
  const p = el.value;
  if (!a || !p) return;
  const r = a.getBoundingClientRect();
  const vw = window.innerWidth;
  const vh = window.innerHeight;

  pos.minWidth = props.matchWidth ? r.width : 0;
  const w = p.offsetWidth;
  const h = p.offsetHeight;

  let left = props.placement === "bottom-end" ? r.right - w : r.left;
  left = Math.min(Math.max(VIEWPORT_PAD, left), vw - w - VIEWPORT_PAD);

  let top = r.bottom + props.gap;
  const roomBelow = vh - VIEWPORT_PAD - top;
  const roomAbove = r.top - props.gap - VIEWPORT_PAD;
  if (h > roomBelow && roomAbove > roomBelow) top = r.top - props.gap - h;
  top = Math.min(Math.max(VIEWPORT_PAD, top), vh - h - VIEWPORT_PAD);

  pos.left = left;
  pos.top = top;
}

function close(reason: "press" | "escape" | "focus") {
  emit("update:open", false);
  emit("dismiss", reason);
}

function inside(node: Node | null) {
  if (!node) return true;
  return !!el.value?.contains(node) || !!props.anchor?.contains(node);
}

function onPointerDown(e: PointerEvent) {
  if (!inside(e.target as Node)) close("press");
}

function onFocusIn(e: FocusEvent) {
  if (!inside(e.target as Node)) close("focus");
}

function onKeydown(e: KeyboardEvent) {
  if (e.key !== "Escape") return;
  // Stacked layers close one at a time: the topmost claims the key.
  e.stopPropagation();
  e.preventDefault();
  close("escape");
}

function onScroll() {
  place();
}

function attach() {
  document.addEventListener("pointerdown", onPointerDown, true);
  document.addEventListener("focusin", onFocusIn, true);
  document.addEventListener("keydown", onKeydown, true);
  window.addEventListener("resize", place);
  window.addEventListener("scroll", onScroll, true);
}

function detach() {
  document.removeEventListener("pointerdown", onPointerDown, true);
  document.removeEventListener("focusin", onFocusIn, true);
  document.removeEventListener("keydown", onKeydown, true);
  window.removeEventListener("resize", place);
  window.removeEventListener("scroll", onScroll, true);
}

watch(
  () => props.open,
  async (v) => {
    detach();
    if (!v) return;
    pos.zIndex = nextZ();
    pos.ready = false;
    await nextTick();
    place();
    pos.ready = true;
    await nextTick();
    attach();
    emit("placed");
  },
  { immediate: true }
);

// The anchor can change while open (one instance serving many rows).
watch(
  () => props.anchor,
  () => void nextTick(place)
);

onBeforeUnmount(detach);

defineExpose({ place });
</script>

<template>
  <Teleport to="body">
    <Transition name="pop">
      <div
        v-if="open"
        ref="el"
        class="popover"
        :class="{ 'is-ready': pos.ready }"
        :style="{
          left: `${pos.left}px`,
          top: `${pos.top}px`,
          minWidth: `${pos.minWidth}px`,
          zIndex: pos.zIndex,
        }"
      >
        <slot />
      </div>
    </Transition>
  </Teleport>
</template>

<style>
.popover {
  position: fixed;
  visibility: hidden;
  max-width: calc(100vw - 16px);
  max-height: calc(100vh - 16px);
  border-radius: var(--r-lg);
  background: var(--bg-menu);
  box-shadow: var(--shadow-float);
  transform-origin: top left;
}

.popover.is-ready {
  visibility: visible;
}

.pop-enter-active,
.pop-leave-active {
  transition:
    opacity var(--dur-fast) var(--ease),
    transform var(--dur-fast) var(--ease);
}

.pop-enter-from,
.pop-leave-to {
  opacity: 0;
  transform: translateY(calc(-1 * var(--s1))) scale(0.98);
}
</style>
