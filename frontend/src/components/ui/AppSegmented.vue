<script setup lang="ts">
// Segmented control: the 40px-tall macOS-style toggle for 2–4 exclusive choices.
defineProps<{
  modelValue: string;
  options: ReadonlyArray<{ label: string; value: string }>;
  disabled?: boolean;
  label?: string;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: string): void }>();
</script>

<template>
  <div class="seg" role="radiogroup" :aria-label="label">
    <button
      v-for="o in options"
      :key="o.value"
      class="seg__item"
      :class="{ 'is-active': o.value === modelValue }"
      type="button"
      role="radio"
      :aria-checked="o.value === modelValue"
      :disabled="disabled"
      @click="emit('update:modelValue', o.value)"
    >
      {{ o.label }}
    </button>
  </div>
</template>

<style scoped>
.seg {
  display: inline-flex;
  flex: none;
  padding: var(--s1);
  border-radius: var(--r-md);
  background: var(--bg-fill);
}

.seg__item {
  height: var(--control-h-sm);
  padding: 0 var(--control-px);
  border-radius: var(--r-sm);
  font-size: 14px;
  font-weight: 500;
  line-height: 1;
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
  box-shadow:
    0 1px 2px rgba(0, 0, 0, 0.08),
    0 0 0 1px rgba(0, 0, 0, 0.03);
}

html.dark .seg__item.is-active {
  background: var(--bg-menu);
  box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.06);
}

.seg__item:disabled {
  opacity: 0.4;
}

.seg__item:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}
</style>
