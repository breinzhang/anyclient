<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { nextZ } from "./zindex";

// Centre-screen dialog surface. Radius grows with width (16 → 40px) so a
// small confirm is crisp and a large editor feels like a sheet. Focus is
// trapped inside while open; Escape and overlay press close it unless told
// not to (e.g. while a save is in flight).
const props = withDefaults(
  defineProps<{
    open: boolean;
    title?: string;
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

const overlay = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const zIndex = ref(0);

const radius = computed(() => {
  if (props.width <= 480) return "var(--r-lg)";
  if (props.width <= 720) return "var(--r-xl)";
  if (props.width < 960) return "var(--r-2xl)";
  return "var(--r-3xl)";
});

function close() {
  emit("update:open", false);
  emit("close");
}

function focusables(): HTMLElement[] {
  if (!panel.value) return [];
  return Array.from(
    panel.value.querySelectorAll<HTMLElement>(
      'button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])'
    )
  ).filter((el) => el.offsetParent !== null && !el.closest(".reveal:not(.is-visible)"));
}

// Focus the field the caller marked, else the first control, else the panel.
async function focusInitial() {
  await nextTick();
  const target =
    panel.value?.querySelector<HTMLElement>("[autofocus]") ??
    focusables()[0] ??
    panel.value;
  target?.focus({ preventScroll: true });
}

function onKeydown(e: KeyboardEvent) {
  // Stacked dialogs: only the topmost one reacts.
  const all = document.querySelectorAll(".overlay");
  if (all[all.length - 1] !== overlay.value) return;

  if (e.key === "Escape" && props.closeOnEsc) {
    e.stopPropagation();
    e.preventDefault();
    close();
    return;
  }
  if (e.key !== "Tab") return;
  const list = focusables();
  if (list.length === 0) {
    e.preventDefault();
    return;
  }
  const first = list[0];
  const last = list[list.length - 1];
  const current = document.activeElement;
  if (e.shiftKey && (current === first || !panel.value?.contains(current))) {
    e.preventDefault();
    last.focus();
  } else if (!e.shiftKey && (current === last || !panel.value?.contains(current))) {
    e.preventDefault();
    first.focus();
  }
}

function onOverlayDown(e: PointerEvent) {
  if (props.closeOnOverlay && e.target === overlay.value) close();
}

watch(
  () => props.open,
  async (v) => {
    document.removeEventListener("keydown", onKeydown, true);
    if (!v) return;
    zIndex.value = nextZ();
    await focusInitial();
    document.addEventListener("keydown", onKeydown, true);
  },
  { immediate: true }
);

onBeforeUnmount(() => document.removeEventListener("keydown", onKeydown, true));
</script>

<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="open"
        ref="overlay"
        class="overlay"
        :style="{ zIndex }"
        @pointerdown="onOverlayDown"
      >
        <div
          ref="panel"
          class="modal"
          role="dialog"
          aria-modal="true"
          tabindex="-1"
          :aria-label="title"
          :style="{ width: `${width}px`, borderRadius: radius }"
        >
          <header v-if="title || $slots.header" class="modal__head">
            <slot name="header">
              <h2 class="t-title">{{ title }}</h2>
            </slot>
          </header>
          <div class="modal__body">
            <slot />
          </div>
          <footer v-if="$slots.footer" class="modal__foot">
            <slot name="footer" />
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: var(--s8);
  background: var(--bg-overlay);
}

.modal {
  display: flex;
  flex-direction: column;
  max-width: 100%;
  max-height: 100%;
  background: var(--bg-menu);
  box-shadow: var(--shadow-modal);
  outline: none;
  overflow: hidden;
}

.modal__head {
  display: flex;
  align-items: center;
  gap: var(--s4);
  flex: none;
  padding: var(--s8) var(--s8) 0;
}

.modal__body {
  flex: 1;
  min-height: 0;
  padding: var(--s6) var(--s8);
  overflow-y: auto;
}

.modal__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: var(--s3);
  flex: none;
  padding: var(--s2) var(--s8) var(--s8);
}

.modal-enter-active,
.modal-leave-active {
  transition: opacity var(--dur) var(--ease);
}

.modal-enter-active .modal,
.modal-leave-active .modal {
  transition:
    opacity var(--dur-slow) var(--ease),
    transform var(--dur-slow) var(--ease);
}

.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}

.modal-enter-from .modal,
.modal-leave-to .modal {
  opacity: 0;
  transform: translateY(var(--s2)) scale(0.97);
}
</style>
