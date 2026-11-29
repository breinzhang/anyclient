<script setup lang="ts">
import { inject } from "vue";
import { FIELD_CTX } from "../../lib/fieldContext";

const props = withDefaults(
  defineProps<{
    modelValue: boolean;
    disabled?: boolean;
    label?: string;
  }>(),
  { label: "开关" }
);

const emit = defineEmits<{ (e: "update:modelValue", v: boolean): void }>();

const fieldCtx = inject(FIELD_CTX, null);
const nativeSwitch = typeof HTMLInputElement !== "undefined" && "switch" in HTMLInputElement.prototype;

function onChange(e: Event) {
  if (props.disabled) return;
  emit("update:modelValue", (e.target as HTMLInputElement).checked);
}
</script>

<template>
  <span class="switch-wrap">
    <input
      :id="fieldCtx?.id"
      type="checkbox"
      class="switch-input"
      v-bind="nativeSwitch ? ({ switch: '' } as Record<string, string>) : { role: 'switch', 'data-switch-fallback': '' }"
      :checked="modelValue"
      :disabled="disabled"
      :aria-label="label"
      :aria-describedby="fieldCtx?.describedBy.value"
      @change="onChange"
    />
  </span>
</template>

<style scoped>
.switch-wrap {
  display: inline-flex;
  align-items: center;
  min-block-size: 24px;
}

.switch-input {
  margin: 0;
  cursor: pointer;
  accent-color: var(--accent);
}

.switch-input:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

/* Fallback switch rendering for Chromium/Firefox where <input type="checkbox" switch> is unsupported */
.switch-input[data-switch-fallback] {
  position: relative;
  appearance: none;
  -webkit-appearance: none;
  width: 36px;
  height: 20px;
  border-radius: 999px;
  border: 1px solid var(--border-control);
  background: var(--bg-fill-active);
  transition:
    background-color var(--dur) var(--ease),
    border-color var(--dur) var(--ease);
}

.switch-input[data-switch-fallback]::after {
  content: "";
  position: absolute;
  inset-block-start: 2px;
  inset-inline-start: 2px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: var(--bg-switch-knob);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.25);
}

@media (prefers-reduced-motion: no-preference) {
  .switch-input[data-switch-fallback]::after {
    transition: translate var(--dur) var(--ease);
  }
}

.switch-input[data-switch-fallback]:checked {
  background: var(--accent);
  border-color: var(--accent);
}

.switch-input[data-switch-fallback]:checked::after {
  translate: 16px 0;
}

.switch-input:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

@media (forced-colors: active) {
  .switch-input[data-switch-fallback] {
    border-color: ButtonBorder;
    background: Canvas;
  }
  .switch-input[data-switch-fallback]::after {
    background: ButtonText;
  }
  .switch-input[data-switch-fallback]:checked {
    background: Highlight;
    border-color: Highlight;
  }
  .switch-input[data-switch-fallback]:checked::after {
    background: HighlightText;
  }
}
</style>
