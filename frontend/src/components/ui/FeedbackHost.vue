<script setup lang="ts">
import { computed, ref, watch } from "vue";
import AppIcon from "./AppIcon.vue";
import AppModal from "./AppModal.vue";
import AppButton from "./AppButton.vue";
import AppInput from "./AppInput.vue";
import {
  acceptDialog,
  cancelDialog,
  dialogs,
  dismissToast,
  isConfirm,
  toast,
  toasts,
  type PromptRequest,
  type ToastType,
} from "../../lib/feedback";

// Renders the toast stack and at most the topmost dialog of the queue.
const TOAST_ICON: Record<ToastType, "checkCircle" | "alert" | "infoCircle"> = {
  success: "checkCircle",
  error: "alert",
  info: "infoCircle",
};

const top = computed(() => dialogs[dialogs.length - 1]);

const promptText = ref("");

watch(top, (d) => {
  if (d && !isConfirm(d)) promptText.value = d.value ?? "";
});

function confirmPrompt(d: PromptRequest) {
  if (!acceptDialog(d, promptText.value.trim())) toast("请输入有效的数字", "error");
}
</script>

<template>
  <!-- toasts -->
  <Teleport to="body">
    <div class="toasts" aria-live="polite">
      <TransitionGroup name="toast">
        <div v-for="t in toasts" :key="t.id" class="toast" :class="`toast--${t.type}`" @click="dismissToast(t.id)">
          <AppIcon :name="TOAST_ICON[t.type]" class="toast__icon" />
          <span class="toast__msg">{{ t.message }}</span>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>

  <!-- dialogs -->
  <AppModal
    :open="dialogs.length > 0"
    :width="400"
    :title="top?.title"
    @update:open="(v: boolean) => !v && top && cancelDialog(top.id)"
  >
    <template v-if="top && isConfirm(top)">
      <p v-if="top.message" class="dialog-msg">{{ top.message }}</p>
    </template>
    <template v-else-if="top">
      <AppInput
        v-model="promptText"
        :placeholder="top.placeholder"
        :mono="top.mono"
        :label="top.label"
        autofocus
        @enter="confirmPrompt(top)"
      />
    </template>
    <template #footer>
      <AppButton @click="top && cancelDialog(top.id)">{{ top?.cancelText ?? "取消" }}</AppButton>
      <AppButton
        variant="primary"
        @click="top && (isConfirm(top) ? acceptDialog(top) : confirmPrompt(top))"
      >
        {{ top?.confirmText }}
      </AppButton>
    </template>
  </AppModal>
</template>

<style scoped>
/* Bottom centre: the one area of every view that holds nothing the user is
   reading or about to click (titles sit top-left, actions top-right). */
.toasts {
  position: fixed;
  bottom: calc(40px + var(--s4));
  left: 50%;
  transform: translateX(-50%);
  z-index: 9000;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--s2);
  pointer-events: none;
}

.toast {
  display: flex;
  align-items: center;
  gap: var(--s3);
  max-width: 640px;
  padding: var(--s3) var(--s5);
  border-radius: var(--r-lg);
  background: var(--bg-menu);
  box-shadow: var(--shadow-float);
  font-size: 14px;
  font-weight: 500;
  pointer-events: auto;
  cursor: default;
}

.toast__icon {
  color: var(--text);
}

.toast--success .toast__icon {
  color: var(--accent);
}

.toast__msg {
  min-width: 0;
  overflow-wrap: anywhere;
}

.toast-enter-active,
.toast-leave-active {
  transition:
    opacity var(--dur) var(--ease),
    transform var(--dur) var(--ease);
}

.toast-enter-from {
  opacity: 0;
  transform: translateY(var(--s4));
}

.toast-leave-to {
  opacity: 0;
  transform: translateY(var(--s2)) scale(0.97);
}

.toast-move {
  transition: transform var(--dur) var(--ease);
}

.dialog-msg {
  font: var(--text-lead);
  color: var(--text-2);
  overflow-wrap: anywhere;
}
</style>
