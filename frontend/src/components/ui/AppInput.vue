<script setup lang="ts">
import { computed, nextTick, ref, useAttrs, watch } from "vue";
import AppIcon from "./AppIcon.vue";

// Text / password / textarea input. Pass `reveal` on password fields to get
// the show/hide toggle; `grow` makes a textarea size itself to its content.
const props = withDefaults(
  defineProps<{
    modelValue: string;
    type?: "text" | "password" | "textarea";
    placeholder?: string;
    disabled?: boolean;
    readonly?: boolean;
    size?: "md" | "sm";
    mono?: boolean;
    bare?: boolean;
    area?: boolean;
    rows?: number;
    grow?: boolean;
    clearable?: boolean;
    reveal?: boolean;
    label?: string;
    autofocus?: boolean;
    spellcheck?: boolean;
  }>(),
  { type: "text", size: "md", rows: 4, spellcheck: false }
);

// class / style / ref address the wrapper (callers size it); everything else
// — aria-label, maxlength, inputmode… — belongs to the native control.
defineOptions({ inheritAttrs: false });

const emit = defineEmits<{
  (e: "update:modelValue", v: string): void;
  (e: "enter", ev: KeyboardEvent): void;
  (e: "esc"): void;
  (e: "blur", ev: FocusEvent): void;
  (e: "focus", ev: FocusEvent): void;
}>();

const el = ref<HTMLInputElement | HTMLTextAreaElement | null>(null);
const shown = ref(false);
const isTextarea = computed(() => props.type === "textarea");
const inputType = computed(() =>
  props.type === "password" ? (shown.value ? "text" : "password") : "text"
);
const canClear = computed(
  () => props.clearable && props.modelValue !== "" && !props.disabled && !props.readonly
);

// Auto-growing textarea: reset the height so scrollHeight reflects the content.
function fit() {
  const t = el.value;
  if (!t || !isTextarea.value || !props.grow) return;
  t.style.height = "auto";
  t.style.height = `${t.scrollHeight}px`;
}

watch(() => props.modelValue, () => void nextTick(fit));

function focus() {
  el.value?.focus();
}

defineExpose({ focus, el });

const controlAttrs = computed(() => {
  const { class: _c, style: _s, ...rest } = useAttrs();
  return rest;
});

const classes = computed(() => [
  "field",
  {
    "field--sm": props.size === "sm",
    "field--bare": props.bare,
    "field--area": props.area,
    mono: props.mono,
    "input--with-trailing": canClear.value || props.reveal,
  },
]);
</script>

<template>
  <div class="input" :class="[{ 'input--textarea': isTextarea }, $attrs.class]" :style="$attrs.style">
    <span v-if="$slots.prefix" class="input__prefix">
      <slot name="prefix" />
    </span>
    <textarea
      v-if="isTextarea"
      ref="el"
      :class="classes"
      :value="modelValue"
      :placeholder="placeholder"
      :rows="rows"
      :disabled="disabled"
      :readonly="readonly"
      :aria-label="label"
      :autofocus="autofocus || undefined"
      :spellcheck="spellcheck"
      v-bind="controlAttrs"
      @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
      @keydown.enter.exact="$emit('enter', $event)"
      @keydown.esc="$emit('esc')"
      @blur="$emit('blur', $event)"
      @focus="$emit('focus', $event)"
    />
    <input
      v-else
      ref="el"
      :class="classes"
      :type="inputType"
      :value="modelValue"
      :placeholder="placeholder"
      :disabled="disabled"
      :readonly="readonly"
      :aria-label="label"
      :autofocus="autofocus || undefined"
      :autocomplete="type === 'password' ? 'off' : undefined"
      :spellcheck="spellcheck"
      v-bind="controlAttrs"
      @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
      @keydown.enter="$emit('enter', $event)"
      @keydown.esc="$emit('esc')"
      @blur="$emit('blur', $event)"
      @focus="$emit('focus', $event)"
    />
    <button
      v-if="canClear"
      class="input__trailing"
      type="button"
      aria-label="清除"
      title="清除"
      @mousedown.prevent
      @click="emit('update:modelValue', '')"
    >
      <AppIcon name="closeCircle" :size="16" />
    </button>
    <button
      v-else-if="reveal"
      class="input__trailing"
      type="button"
      :aria-label="shown ? '隐藏' : '显示'"
      :title="shown ? '隐藏' : '显示'"
      @mousedown.prevent
      @click="shown = !shown"
    >
      <AppIcon :name="shown ? 'eyeOff' : 'eye'" :size="16" />
    </button>
  </div>
</template>

<style scoped>
.input {
  position: relative;
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
}

.input__prefix {
  position: absolute;
  left: var(--s3);
  display: inline-grid;
  place-items: center;
  color: var(--text-2);
  pointer-events: none;
}

.input__prefix + :deep(.field) {
  padding-left: var(--s10);
}

.input--textarea {
  display: block;
}

.input__trailing {
  position: absolute;
  right: var(--s2);
  top: 50%;
  transform: translateY(-50%);
  width: var(--control-h-sm);
  height: var(--control-h-sm);
  display: grid;
  place-items: center;
  border-radius: var(--r-sm);
  color: var(--text-2);
}

.input__trailing:hover {
  color: var(--text);
  background: var(--bg-hover);
}

.input--with-trailing :deep(.field) {
  padding-right: var(--s10);
}

.input :deep(.field--area) {
  height: 100%;
}
</style>
