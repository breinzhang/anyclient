<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from "vue";
import AppIconButton from "./AppIconButton.vue";
import { closeDialogWithFallback } from "../../lib/topLayer";

// Native top-layer modal <dialog> with closedby light-dismiss + Safari/Firefox fallbacks.
const props = withDefaults(
  defineProps<{
    open: boolean;
    title?: string;
    subtitle?: string;
    width?: number;
    closeOnOverlay?: boolean;
    closeOnEsc?: boolean;
  }>(),
  { width: 560, closeOnOverlay: true, closeOnEsc: true }
);

const emit = defineEmits<{
  (e: "update:open", v: boolean): void;
  (e: "close"): void;
}>();

const dialogEl = ref<HTMLDialogElement | null>(null);
const titleId = useId();
const closedBySupported = typeof HTMLDialogElement !== "undefined" && "closedBy" in HTMLDialogElement.prototype;

const closedByValue = computed(() => {
  if (!props.closeOnEsc) return "none";
  return props.closeOnOverlay ? "any" : "closerequest";
});

let syncingFromClose = false;

async function requestClose() {
  const el = dialogEl.value;
  if (!el || !el.open) return;
  await closeDialogWithFallback(el);
}

function onCancel(e: Event) {
  e.preventDefault();
  if (!props.closeOnEsc) return;
  void requestClose();
}

function onNativeClose() {
  const el = dialogEl.value;
  if (el) el.returnValue = "";
  if (props.open) {
    syncingFromClose = true;
    emit("update:open", false);
    emit("close");
    void nextTick(() => {
      syncingFromClose = false;
    });
  }
}

// Fallback light-dismiss for Safari / browsers without HTMLDialogElement.prototype.closedBy
let pressedOutside = false;

function isOutsideDialog(e: PointerEvent, dialog: HTMLDialogElement): boolean {
  const r = dialog.getBoundingClientRect();
  return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
}

function onPointerDown(e: PointerEvent) {
  const el = dialogEl.value;
  if (!el || closedBySupported || !props.closeOnOverlay || !props.closeOnEsc) {
    pressedOutside = false;
    return;
  }
  pressedOutside = isOutsideDialog(e, el);
}

function onPointerUp(e: PointerEvent) {
  const el = dialogEl.value;
  if (!el || closedBySupported || !props.closeOnOverlay || !props.closeOnEsc) return;
  if (pressedOutside && isOutsideDialog(e, el)) {
    pressedOutside = false;
    void requestClose();
  } else {
    pressedOutside = false;
  }
}

watch(
  () => props.open,
  async (v) => {
    await nextTick();
    const el = dialogEl.value;
    if (!el) return;
    if (v) {
      el.removeAttribute("data-closing");
      if (!el.open) {
        el.showModal();
        const target = el.querySelector<HTMLElement>("[autofocus]");
        target?.focus({ preventScroll: true });
      }
    } else if (!syncingFromClose && el.open) {
      await closeDialogWithFallback(el);
    }
  },
  { immediate: true }
);

onMounted(() => {
  const el = dialogEl.value;
  if (props.open && el && !el.open) {
    el.showModal();
  }
});

onBeforeUnmount(() => {
  const el = dialogEl.value;
  if (el?.open) el.close();
});
</script>

<template>
  <dialog
    ref="dialogEl"
    class="modal"
    :aria-labelledby="title || $slots.header ? titleId : undefined"
    :closedby="closedByValue"
    :style="{ inlineSize: `min(${width}px, calc(100vw - 2rem))` }"
    @cancel="onCancel"
    @close="onNativeClose"
    @pointerdown="onPointerDown"
    @pointerup="onPointerUp"
  >
    <header v-if="title || $slots.header" class="modal__head">
      <div class="modal__head-main">
        <slot name="header">
          <h1 :id="titleId" class="modal__title">{{ title }}</h1>
        </slot>
        <p v-if="subtitle" class="modal__subtitle">{{ subtitle }}</p>
      </div>
      <AppIconButton
        icon="x"
        label="关闭"
        size="sm"
        class="modal__close"
        :disabled="!closeOnEsc"
        @click="requestClose"
      />
    </header>
    <div class="modal__body">
      <slot />
    </div>
    <footer v-if="$slots.footer" class="modal__foot">
      <slot name="footer" />
    </footer>
  </dialog>
</template>

<style>
dialog.modal {
  margin: auto;
  padding: 0;
  max-width: calc(100vw - 2rem);
  max-height: calc(100dvh - 2rem);
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-xl);
  background: var(--bg-elevated);
  color: var(--text);
  box-shadow: var(--shadow-modal);
  overflow: hidden;
  opacity: 0;
  transition-property: opacity, transform, display, overlay;
  transition-duration: var(--dur-slow);
  transition-timing-function: var(--ease);
  transition-behavior: allow-discrete;
}

@media (prefers-reduced-motion: no-preference) {
  dialog.modal {
    transform: translateY(8px) scale(0.98);
  }
}

@media (prefers-reduced-motion: reduce) {
  dialog.modal {
    transition-duration: 90ms;
  }
}

dialog.modal[open]:not([data-closing]) {
  display: flex;
  flex-direction: column;
  opacity: 1;

  @starting-style {
    opacity: 0;
  }

  @media (prefers-reduced-motion: no-preference) {
    transform: translateY(0) scale(1);

    @starting-style {
      transform: translateY(8px) scale(0.98);
    }
  }
}

dialog.modal[open][data-closing] {
  display: flex;
  flex-direction: column;
}

dialog.modal:modal {
  overscroll-behavior: contain;
}

dialog.modal::backdrop {
  background: transparent;
  overflow: hidden;
  overscroll-behavior: contain;
  transition-property: background-color, display, overlay;
  transition-duration: var(--dur);
  transition-timing-function: var(--ease);
  transition-behavior: allow-discrete;
}

dialog.modal[open]:not([data-closing])::backdrop {
  background: var(--bg-overlay);

  @starting-style {
    background: transparent;
  }
}

.modal__head {
  display: flex;
  align-items: center;
  gap: var(--s3);
  flex: none;
  padding: var(--s3) var(--s4);
  border-block-end: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
}

.modal__head-main {
  display: flex;
  align-items: center;
  gap: var(--s2);
  flex: 1;
  min-width: 0;
}

.modal__title {
  font: var(--text-title);
  color: var(--text);
  margin: 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  text-wrap: balance;
}

.modal__subtitle {
  font-size: var(--fs-xs);
  color: var(--text-2);
}

.modal__close {
  margin-inline-start: auto;
}

.modal__body {
  flex: 1;
  min-height: 0;
  padding: var(--s4) var(--s5);
  overflow-y: auto;
}

.modal__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--s2);
  flex: none;
  padding: var(--s3) var(--s4);
  border-block-start: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
}
</style>
