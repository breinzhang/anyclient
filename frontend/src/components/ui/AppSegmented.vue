<script setup lang="ts">
import { ref } from "vue";

const props = defineProps<{
  modelValue: string;
  options: ReadonlyArray<{ label: string; value: string }>;
  disabled?: boolean;
  label?: string;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: string): void }>();
const btnRefs = ref<HTMLButtonElement[]>([]);

function onKeydown(e: KeyboardEvent, idx: number) {
  if (props.disabled || props.options.length === 0) return;
  let nextIdx = -1;
  if (e.key === "ArrowRight" || e.key === "ArrowDown") {
    nextIdx = (idx + 1) % props.options.length;
  } else if (e.key === "ArrowLeft" || e.key === "ArrowUp") {
    nextIdx = (idx - 1 + props.options.length) % props.options.length;
  } else if (e.key === "Home") {
    nextIdx = 0;
  } else if (e.key === "End") {
    nextIdx = props.options.length - 1;
  }
  if (nextIdx >= 0) {
    e.preventDefault();
    emit("update:modelValue", props.options[nextIdx].value);
    btnRefs.value[nextIdx]?.focus();
  }
}
</script>

<template>
  <div class="seg" role="radiogroup" :aria-label="label">
    <button
      v-for="(o, idx) in options"
      :key="o.value"
      ref="btnRefs"
      class="seg__item"
      :class="{ 'is-active': o.value === modelValue }"
      type="button"
      role="radio"
      :aria-checked="o.value === modelValue"
      :tabindex="o.value === modelValue ? 0 : -1"
      :disabled="disabled"
      @click="emit('update:modelValue', o.value)"
      @keydown="onKeydown($event, idx)"
    >
      {{ o.label }}
    </button>
  </div>
</template>

<style scoped>
.seg {
  display: inline-flex;
  flex: none;
  padding: 2px;
  border-radius: var(--r-md);
  border: 1px solid var(--border-subtle);
  background: var(--bg-fill);
}

.seg__item {
  min-block-size: calc(var(--control-h-sm) - 4px);
  padding: 0.1875rem var(--control-px);
  border-radius: var(--r-sm);
  font-size: var(--fs-sm);
  font-weight: 500;
  line-height: 1.2;
  color: var(--text-2);
  white-space: nowrap;
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease),
    box-shadow var(--dur-fast) var(--ease);
}

.seg__item:hover:not(.is-active):not(:disabled) {
  color: var(--text);
}

.seg__item.is-active {
  background: var(--bg);
  color: var(--text);
  box-shadow: var(--shadow-sm);
}

.seg__item:disabled {
  opacity: 0.45;
}

.seg__item:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

@media (forced-colors: active) {
  .seg__item.is-active {
    border: 1px solid Highlight;
  }
}
</style>
