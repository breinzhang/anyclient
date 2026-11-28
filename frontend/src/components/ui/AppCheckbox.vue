<script setup lang="ts">
// Native checkbox restyled: the input keeps keyboard and screen-reader
// behaviour, the box is drawn by CSS so it follows the radius scale.
const props = withDefaults(
  defineProps<{
    modelValue: boolean;
    indeterminate?: boolean;
    disabled?: boolean;
    label?: string;
  }>(),
  { label: "选择" }
);

const emit = defineEmits<{ (e: "update:modelValue", v: boolean): void }>();

function toggle() {
  if (!props.disabled) emit("update:modelValue", !props.modelValue);
}
</script>

<template>
  <input
    type="checkbox"
    class="checkbox"
    :class="{ 'is-indeterminate': indeterminate }"
    :checked="modelValue"
    :disabled="disabled"
    :aria-label="label"
    @change="toggle"
  />
</template>

<style scoped>
.checkbox {
  position: relative;
  width: var(--s5);
  height: var(--s5);
  flex: none;
  margin: 0;
  appearance: none;
  -webkit-appearance: none;
  border: 1.5px solid var(--border);
  border-radius: var(--r-sm);
  background: transparent;
  cursor: pointer;
  transition:
    background-color var(--dur-fast) var(--ease),
    border-color var(--dur-fast) var(--ease);
}

.checkbox:hover:not(:disabled) {
  border-color: var(--text-2);
}

.checkbox:checked,
.checkbox.is-indeterminate {
  background: var(--text);
  border-color: var(--text);
}

.checkbox:disabled {
  opacity: 0.4;
  cursor: default;
}

/* The tick is a rotated box edge, so it scales crisply at any zoom. */
.checkbox::after {
  content: "";
  position: absolute;
  left: 6px;
  top: 2px;
  width: 5px;
  height: 11px;
  border: solid var(--bg);
  border-width: 0 2px 2px 0;
  opacity: 0;
  transform: rotate(45deg) scale(0.6);
  transition:
    opacity var(--dur-fast) var(--ease),
    transform var(--dur-fast) var(--ease);
}

.checkbox:checked::after {
  opacity: 1;
  transform: rotate(45deg) scale(1);
}

.checkbox.is-indeterminate::after {
  left: 4px;
  top: 8px;
  width: 10px;
  height: 0;
  border-width: 0 0 2px 0;
  opacity: 1;
  transform: none;
}

.checkbox:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
</style>
