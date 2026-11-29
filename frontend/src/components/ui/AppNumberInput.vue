<script setup lang="ts">
import { inject, ref, watch } from "vue";
import { FIELD_CTX } from "../../lib/fieldContext";

const props = withDefaults(
  defineProps<{
    modelValue: number | null;
    min?: number;
    max?: number;
    step?: number;
    precision?: number;
    placeholder?: string;
    disabled?: boolean;
    size?: "md" | "sm";
    mono?: boolean;
    bare?: boolean;
    label?: string;
  }>(),
  { step: 1, precision: 0, size: "md" }
);

const emit = defineEmits<{
  (e: "update:modelValue", v: number | null): void;
  (e: "enter", ev: KeyboardEvent): void;
  (e: "blur", ev: FocusEvent): void;
  (e: "focus", ev: FocusEvent): void;
}>();

const fieldCtx = inject(FIELD_CTX, null);
const el = ref<HTMLInputElement | null>(null);
const text = ref(props.modelValue === null ? "" : String(props.modelValue));

function clamp(n: number): number {
  let v = n;
  if (props.min !== undefined) v = Math.max(props.min, v);
  if (props.max !== undefined) v = Math.min(props.max, v);
  const f = 10 ** props.precision;
  return Math.round(v * f) / f;
}

function commit(s: string) {
  const t = s.trim();
  if (t === "") {
    emit("update:modelValue", null);
    return;
  }
  const n = Number(t);
  if (Number.isFinite(n)) emit("update:modelValue", clamp(n));
}

function onInput(s: string) {
  text.value = s;
  if (s.trim() !== "" && Number.isFinite(Number(s))) commit(s);
}

function onStep(e: KeyboardEvent, dir: -1 | 1) {
  const base = props.modelValue ?? props.min ?? 0;
  emit("update:modelValue", clamp(base + dir * props.step));
  e.preventDefault();
}

function onKeydown(e: KeyboardEvent) {
  if (e.key === "Enter") {
    if (e.isComposing || e.keyCode === 229) return;
    emit("enter", e);
  } else if (e.key === "ArrowUp") {
    onStep(e, 1);
  } else if (e.key === "ArrowDown") {
    onStep(e, -1);
  }
}

function focus() {
  el.value?.focus();
}

watch(
  () => props.modelValue,
  (v) => {
    if (document.activeElement === el.value && text.value !== "" && Number(text.value) === v) return;
    text.value = v === null ? "" : String(v);
  }
);

defineExpose({ focus });
</script>

<template>
  <input
    :id="fieldCtx?.id"
    ref="el"
    :value="text"
    class="field"
    :class="[`field--${size}`, { mono, 'field--bare': bare }]"
    type="text"
    inputmode="decimal"
    :placeholder="placeholder"
    :disabled="disabled"
    :aria-label="label"
    :aria-describedby="fieldCtx?.describedBy.value"
    spellcheck="false"
    autocomplete="off"
    @input="onInput(($event.target as HTMLInputElement).value)"
    @focus="emit('focus', $event)"
    @blur="commit(($event.target as HTMLInputElement).value); emit('blur', $event)"
    @keydown="onKeydown"
  />
</template>
