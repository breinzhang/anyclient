<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import AppIcon from "./AppIcon.vue";
import AppModal from "./AppModal.vue";
import AppButton from "./AppButton.vue";
import AppInput from "./AppInput.vue";
import AppField from "./AppField.vue";
import { hasNativePopover } from "../../lib/topLayer";
import {
  acceptDialog,
  cancelDialog,
  dialogs,
  dismissToast,
  isConfirm,
  pauseToast,
  resumeToast,
  toasts,
  type PromptRequest,
  type ToastType,
} from "../../lib/feedback";

const TOAST_ICON: Record<ToastType, "checkCircle" | "alert" | "infoCircle"> = {
  success: "checkCircle",
  error: "alert",
  info: "infoCircle",
};

const nativePopover = hasNativePopover();
const toastHost = ref<HTMLElement | null>(null);
const liveAnnouncement = ref("");

watch(
  () => toasts.length,
  async (len, prevLen = 0) => {
    if (len > prevLen) {
      const latest = toasts[len - 1];
      if (latest) {
        const doc = document as Document & { ariaNotify?: (msg: string) => void };
        if (typeof doc.ariaNotify === "function") {
          doc.ariaNotify(latest.message);
        } else {
          liveAnnouncement.value = latest.message;
        }
      }
    }
    await nextTick();
    const el = toastHost.value;
    if (!el || !nativePopover) return;
    if (len > 0 && !el.matches(":popover-open")) {
      el.showPopover();
    } else if (len === 0 && el.matches(":popover-open")) {
      el.hidePopover();
    }
  },
  { immediate: true }
);

const top = computed(() => dialogs[dialogs.length - 1]);
const promptText = ref("");
const promptError = ref("");

watch(top, (d) => {
  promptError.value = "";
  if (d && !isConfirm(d)) promptText.value = d.value ?? "";
});

function confirmPrompt(d: PromptRequest) {
  if (!acceptDialog(d, promptText.value.trim())) {
    promptError.value = "请输入有效的整数秒";
  }
}
</script>

<template>
  <!-- Accessible live announcer fallback when ariaNotify is absent -->
  <div role="status" aria-live="polite" class="visually-hidden">{{ liveAnnouncement }}</div>

  <!-- Top-layer manual popover toast region -->
  <div
    ref="toastHost"
    :popover="nativePopover ? 'manual' : undefined"
    role="region"
    aria-label="通知"
    class="toasts"
    :class="{ 'is-empty': toasts.length === 0 }"
  >
    <TransitionGroup name="toast">
      <div
        v-for="t in toasts"
        :key="t.id"
        class="toast"
        :class="`toast--${t.type}`"
        @mouseenter="pauseToast(t.id)"
        @mouseleave="resumeToast(t.id)"
        @focusin="pauseToast(t.id)"
        @focusout="resumeToast(t.id)"
      >
        <AppIcon :name="TOAST_ICON[t.type]" class="toast__icon" />
        <span class="toast__msg">{{ t.message }}</span>
        <button
          type="button"
          class="toast__close"
          aria-label="关闭通知"
          @click="dismissToast(t.id)"
        >
          <AppIcon name="x" :size="14" />
        </button>
      </div>
    </TransitionGroup>
  </div>

  <!-- Confirm / Prompt modal -->
  <AppModal
    :open="dialogs.length > 0"
    :width="420"
    :title="top?.title"
    @update:open="(v: boolean) => !v && top && cancelDialog(top.id)"
  >
    <template v-if="top && isConfirm(top)">
      <p v-if="top.message" class="dialog-msg">{{ top.message }}</p>
    </template>
    <template v-else-if="top">
      <form id="feedback-prompt-form" @submit.prevent="confirmPrompt(top)">
        <AppField :label="top.label" :error="promptError" stacked>
          <AppInput
            v-model="promptText"
            :placeholder="top.placeholder"
            :mono="top.mono"
            autofocus
            @update:model-value="promptError = ''"
          />
        </AppField>
      </form>
    </template>
    <template #footer>
      <AppButton
        :autofocus="top && isConfirm(top) && top.destructive ? true : undefined"
        @click="top && cancelDialog(top.id)"
      >
        {{ top?.cancelText ?? "取消" }}
      </AppButton>
      <AppButton
        v-if="top && isConfirm(top)"
        :variant="top.destructive ? 'danger-solid' : 'primary'"
        :autofocus="!top.destructive ? true : undefined"
        @click="acceptDialog(top)"
      >
        {{ top.confirmText }}
      </AppButton>
      <AppButton
        v-else-if="top"
        type="submit"
        form="feedback-prompt-form"
        variant="primary"
      >
        {{ top.confirmText }}
      </AppButton>
    </template>
  </AppModal>
</template>

<style scoped>
.toasts {
  position: fixed;
  inset: auto;
  inset-block-end: calc(2.25rem + var(--s3));
  inset-inline-end: var(--s4);
  margin: 0;
  padding: 0;
  border: 0;
  background: transparent;
  overflow: visible;
  z-index: 9000;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: var(--s2);
  pointer-events: none;
}

.toasts.is-empty {
  display: none;
}

.toast {
  display: flex;
  align-items: center;
  gap: var(--s2);
  max-width: min(440px, calc(100vw - 2rem));
  padding: var(--s2) var(--s2) var(--s2) var(--s3);
  border-radius: var(--r-md);
  border: 1px solid var(--border-subtle);
  border-inline-start: 3px solid var(--accent);
  background: var(--bg-elevated);
  color: var(--text);
  box-shadow: var(--shadow-float);
  font-size: var(--fs-sm);
  font-weight: 500;
  pointer-events: auto;
}

.toast--success {
  border-inline-start-color: var(--success);
}

.toast--success .toast__icon {
  color: var(--success);
}

.toast--error {
  border-inline-start-color: var(--danger);
}

.toast--error .toast__icon {
  color: var(--danger);
}

.toast--info .toast__icon {
  color: var(--accent);
}

.toast__msg {
  flex: 1;
  min-width: 0;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.toast__close {
  display: inline-grid;
  place-items: center;
  width: 24px;
  height: 24px;
  flex: none;
  border-radius: var(--r-xs);
  color: var(--text-2);
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease);
}

.toast__close:hover {
  background: var(--bg-hover);
  color: var(--text);
}

.toast-enter-active,
.toast-leave-active {
  transition:
    opacity var(--dur) var(--ease),
    transform var(--dur) var(--ease);
}

.toast-enter-from {
  opacity: 0;
  transform: translateY(var(--s2));
}

.toast-leave-to {
  opacity: 0;
  transform: translateX(var(--s4));
}

.toast-move {
  transition: transform var(--dur) var(--ease);
}

@media (prefers-reduced-motion: reduce) {
  .toast-enter-from,
  .toast-leave-to {
    transform: none;
  }
}

.dialog-msg {
  font: var(--text-body);
  color: var(--text-2);
  overflow-wrap: anywhere;
  text-wrap: pretty;
}
</style>
