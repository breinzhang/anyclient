<script setup lang="ts">
import { computed, inject, nextTick, ref, useAttrs, watch } from "vue";
import AppIcon from "./AppIcon.vue";
import { FIELD_CTX } from "../../lib/fieldContext";

const props = withDefaults(
  defineProps<{
    modelValue: string;
    type?: "text" | "password" | "textarea" | "search";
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
    required?: boolean;
  }>(),
  { type: "text", size: "md", rows: 4, spellcheck: false }
);

defineOptions({ inheritAttrs: false });

const emit = defineEmits<{
  (e: "update:modelValue", v: string): void;
  (e: "enter", ev: KeyboardEvent): void;
  (e: "esc"): void;
  (e: "blur", ev: FocusEvent): void;
  (e: "focus", ev: FocusEvent): void;
}>();

const fieldCtx = inject(FIELD_CTX, null);
const el = ref<HTMLInputElement | HTMLTextAreaElement | null>(null);
const shown = ref(false);
const isTextarea = computed(() => props.type === "textarea");
const inputType = computed(() =>
  props.type === "password" ? (shown.value ? "text" : "password") : props.type === "search" ? "search" : "text"
);
const canClear = computed(
  () => props.clearable && props.modelValue !== "" && !props.disabled && !props.readonly
);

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

function onKeydown(e: KeyboardEvent) {
  if (e.key === "Enter") {
    // Prevent premature submission while IME composition is active (including Safari keyCode 229).
    if (e.isComposing || e.keyCode === 229) return;
    if (isTextarea.value && (e.shiftKey || e.ctrlKey || e.metaKey || e.altKey)) return;
    emit("enter", e);
  } else if (e.key === "Escape") {
    emit("esc");
  }
}

defineExpose({ focus, el });

const attrs = useAttrs();
const controlAttrs = computed(() => {
  const { class: _c, style: _s, id, ...rest } = attrs;
  return {
    id: (id as string | undefined) ?? fieldCtx?.id,
    ...rest,
  };
});

const isIdentifier = computed(() => props.mono || props.type === "password" || props.type === "search");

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
  <div class="input" :class="[{ 'input--textarea': isTextarea }, $attrs.class]" :style="($attrs.style as any)">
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
      :required="required || undefined"
      :aria-label="label"
      :aria-describedby="fieldCtx?.describedBy.value"
      :aria-invalid="fieldCtx?.invalid.value ? 'true' : undefined"
      :autofocus="autofocus || undefined"
      :spellcheck="spellcheck"
      :autocorrect="isIdentifier ? 'off' : undefined"
      :autocapitalize="isIdentifier ? 'none' : undefined"
      v-bind="controlAttrs"
      @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
      @keydown="onKeydown"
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
      :required="required || undefined"
      :aria-label="label"
      :aria-describedby="fieldCtx?.describedBy.value"
      :aria-invalid="fieldCtx?.invalid.value ? 'true' : undefined"
      :autofocus="autofocus || undefined"
      :autocomplete="type === 'password' ? 'off' : undefined"
      :spellcheck="spellcheck"
      :autocorrect="isIdentifier ? 'off' : undefined"
      :autocapitalize="isIdentifier ? 'none' : undefined"
      v-bind="controlAttrs"
      @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
      @keydown="onKeydown"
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
      <AppIcon name="closeCircle" :size="14" />
    </button>
    <button
      v-else-if="reveal"
      class="input__trailing"
      type="button"
      :aria-pressed="shown"
      :aria-label="shown ? '隐藏' : '显示'"
      :title="shown ? '隐藏' : '显示'"
      @mousedown.prevent
      @click="shown = !shown"
    >
      <AppIcon :name="shown ? 'eyeOff' : 'eye'" :size="15" />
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
  inset-inline-start: var(--s2);
  display: inline-grid;
  place-items: center;
  color: var(--text-3);
  pointer-events: none;
}

.input__prefix + :deep(.field) {
  padding-inline-start: 2rem;
}

.input--textarea {
  display: block;
}

.input__trailing {
  position: absolute;
  inset-inline-end: 4px;
  top: 50%;
  transform: translateY(-50%);
  width: 24px;
  height: 24px;
  display: grid;
  place-items: center;
  border-radius: var(--r-xs);
  color: var(--text-3);
  transition:
    color var(--dur-fast) var(--ease),
    background-color var(--dur-fast) var(--ease);
}

.input__trailing:hover {
  color: var(--text);
  background: var(--bg-hover);
}

.input--with-trailing :deep(.field) {
  padding-inline-end: 2rem;
}

.input :deep(.field--area) {
  height: 100%;
}

/* Hide browser native search cancel icon since we render our own consistent clearable button */
.input :deep(input[type="search"]::-webkit-search-cancel-button) {
  -webkit-appearance: none;
}
</style>
