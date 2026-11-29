<script setup lang="ts">
import { nextTick, onBeforeUnmount, reactive, ref, useId, watch } from "vue";
import { hasAnchorPositioning, hasNativePopover } from "../../lib/topLayer";

// In-tree native [popover="auto"] panel anchored to a trigger element.
// Kept in-place (NOT teleported to body) so popovers opened inside a modal
// <dialog> stay inside its non-inert subtree and layer above it in the top layer.
const props = withDefaults(
  defineProps<{
    open: boolean;
    anchor: HTMLElement | null;
    placement?: "bottom-start" | "bottom-end";
    gap?: number;
    matchWidth?: boolean;
  }>(),
  { placement: "bottom-start", gap: 6, matchWidth: false }
);

const emit = defineEmits<{
  (e: "update:open", v: boolean): void;
  (e: "dismiss", reason: "press" | "escape" | "focus"): void;
  (e: "placed"): void;
}>();

const VIEWPORT_PAD = 8;
const nativePopover = hasNativePopover();
const nativeAnchor = hasAnchorPositioning();
const anchorToken = `--anchor-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;

const el = ref<HTMLElement | null>(null);
const pos = reactive({ left: 0, top: 0, minWidth: 0, ready: false });
let activeAnchorEl: HTMLElement | null = null;
let lastCloseReason: "press" | "escape" | "focus" = "press";

function bindAnchorName(target: HTMLElement | null) {
  if (activeAnchorEl && activeAnchorEl !== target) {
    activeAnchorEl.style.removeProperty("anchor-name");
  }
  activeAnchorEl = target;
  if (target && nativeAnchor) {
    target.style.setProperty("anchor-name", anchorToken);
  }
}

function placeFallback() {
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

function place() {
  if (!props.anchor || !el.value) return;
  if (nativeAnchor) {
    pos.minWidth = props.matchWidth ? props.anchor.getBoundingClientRect().width : 0;
  } else {
    placeFallback();
  }
}

function close(reason: "press" | "escape" | "focus") {
  lastCloseReason = reason;
  if (nativePopover && el.value?.matches(":popover-open")) {
    el.value.hidePopover();
  } else {
    emit("update:open", false);
    emit("dismiss", reason);
  }
}

function inside(node: Node | null) {
  if (!node) return true;
  return !!el.value?.contains(node) || !!props.anchor?.contains(node);
}

function onPointerDown(e: PointerEvent) {
  if (!inside(e.target as Node)) {
    lastCloseReason = "press";
    if (!nativePopover) close("press");
  }
}

function onFocusIn(e: FocusEvent) {
  if (!inside(e.target as Node)) close("focus");
}

function onKeydown(e: KeyboardEvent) {
  if (e.key !== "Escape") return;
  lastCloseReason = "escape";
  if (!nativePopover) {
    e.stopPropagation();
    e.preventDefault();
    close("escape");
  }
}

function onToggle(e: Event) {
  const te = e as ToggleEvent;
  if (te.newState === "closed" && props.open) {
    emit("update:open", false);
    emit("dismiss", lastCloseReason);
    lastCloseReason = "press";
  }
}

function onScroll() {
  if (!nativeAnchor) placeFallback();
}

function attach() {
  document.addEventListener("pointerdown", onPointerDown, true);
  document.addEventListener("focusin", onFocusIn, true);
  document.addEventListener("keydown", onKeydown, true);
  if (!nativeAnchor) {
    window.addEventListener("resize", placeFallback);
    window.addEventListener("scroll", onScroll, true);
  }
}

function detach() {
  document.removeEventListener("pointerdown", onPointerDown, true);
  document.removeEventListener("focusin", onFocusIn, true);
  document.removeEventListener("keydown", onKeydown, true);
  window.removeEventListener("resize", placeFallback);
  window.removeEventListener("scroll", onScroll, true);
}

watch(
  () => props.open,
  async (v) => {
    detach();
    if (!v) {
      if (nativePopover && el.value?.matches(":popover-open")) {
        el.value.hidePopover();
      }
      pos.ready = false;
      bindAnchorName(null);
      return;
    }
    bindAnchorName(props.anchor);
    pos.ready = false;
    await nextTick();
    const p = el.value;
    if (!p) return;
    if (nativePopover) {
      if (!p.matches(":popover-open")) {
        try {
          (p as HTMLElement & { showPopover: (opts?: { source?: HTMLElement }) => void }).showPopover({
            source: props.anchor ?? undefined,
          });
        } catch {
          p.showPopover();
        }
      }
    }
    place();
    pos.ready = true;
    await nextTick();
    attach();
    emit("placed");
  },
  { immediate: true }
);

watch(
  () => props.anchor,
  async (a) => {
    if (!props.open) return;
    bindAnchorName(a);
    await nextTick();
    place();
  }
);

onBeforeUnmount(() => {
  detach();
  if (nativePopover && el.value?.matches(":popover-open")) {
    el.value.hidePopover();
  }
  bindAnchorName(null);
});

defineExpose({ place });
</script>

<template>
  <div
    ref="el"
    :popover="nativePopover ? 'auto' : undefined"
    class="popover"
    :class="[
      `popover--${placement}`,
      {
        'is-ready': pos.ready,
        'is-open-fallback': !nativePopover && open,
        'is-anchored': nativeAnchor,
      },
    ]"
    :style="{
      '--_gap': `${gap}px`,
      positionAnchor: nativeAnchor ? anchorToken : undefined,
      left: !nativeAnchor ? `${pos.left}px` : undefined,
      top: !nativeAnchor ? `${pos.top}px` : undefined,
      minWidth: `${pos.minWidth}px`,
    }"
    @toggle="onToggle"
  >
    <slot v-if="open" />
  </div>
</template>

<style>
.popover {
  margin: 0;
  padding: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-lg);
  background: var(--bg-elevated);
  color: var(--text);
  box-shadow: var(--shadow-float);
  max-width: calc(100vw - 16px);
  max-height: calc(100vh - 16px);
  overflow: visible;
  transform-origin: top left;
}

.popover--bottom-end {
  transform-origin: top right;
}

.popover:not([popover]) {
  display: none;
  position: fixed;
  z-index: 4000;
}

.popover.is-open-fallback:not([popover]) {
  display: block;
}

@supports (position-area: block-end) {
  .popover.is-anchored {
    inset: auto;
    margin: 0;
    margin-block-start: var(--_gap, 6px);
    position-area: block-end span-inline-end;
    position-try-fallbacks: flip-block, flip-inline, flip-block flip-inline;
  }

  .popover.is-anchored.popover--bottom-end {
    position-area: block-end span-inline-start;
  }
}

@supports not (position-area: block-end) {
  .popover {
    position: fixed;
    inset: auto;
    margin: 0;
  }
}

.popover[popover]:not(.is-ready) {
  visibility: hidden;
}

@media (prefers-reduced-motion: no-preference) {
  .popover[popover] {
    opacity: 0;
    transition-property: opacity, translate, display, overlay;
    transition-duration: var(--dur-fast);
    transition-timing-function: var(--ease);
    transition-behavior: allow-discrete;
  }

  @supports selector(:popover-open) {
    .popover[popover] {
      translate: 0 -4px;
    }
  }

  .popover[popover]:is(:popover-open, .\:popover-open) {
    opacity: 1;
    translate: 0 0;

    @starting-style {
      opacity: 0;
      translate: 0 -4px;
    }
  }
}
</style>
