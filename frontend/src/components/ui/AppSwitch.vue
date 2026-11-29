<script setup lang="ts">
// Toggle switch. A real button underneath, so Space/Enter and focus work.
const props = withDefaults(
  defineProps<{
    modelValue: boolean;
    disabled?: boolean;
    label?: string;
  }>(),
  { label: "开关" }
);

const emit = defineEmits<{ (e: "update:modelValue", v: boolean): void }>();

function toggle() {
  if (!props.disabled) emit("update:modelValue", !props.modelValue);
}
</script>

<template>
  <button
    class="switch"
    :class="{ 'is-on': modelValue }"
    type="button"
    role="switch"
    :aria-checked="modelValue"
    :aria-label="label"
    :disabled="disabled"
    @click="toggle"
  >
    <span class="switch__knob" />
  </button>
</template>

<style scoped>
.switch {
  position: relative;
  width: 44px;
  height: var(--s6);
  flex: none;
  border-radius: var(--r-md);
  background: var(--bg-active);
  transition: background-color var(--dur) var(--ease);
}

html.dark .switch:not(.is-on) {
  background: rgba(255, 255, 255, 0.2);
}

.switch.is-on {
  background: var(--accent);
}

.switch:disabled {
  opacity: 0.4;
}

.switch__knob {
  position: absolute;
  left: 2px;
  top: 2px;
  width: var(--s5);
  height: var(--s5);
  border-radius: 50%;
  background: var(--bg-switch-knob);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.2);
  transition: transform var(--dur) var(--ease);
}

.switch.is-on .switch__knob {
  transform: translateX(20px);
}

.switch:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}
</style>
