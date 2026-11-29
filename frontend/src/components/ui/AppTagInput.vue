<script setup lang="ts">
import { ref } from "vue";
import AppIcon from "./AppIcon.vue";

// Tag editor for string lists (DynamoDB sets). Enter or comma commits the
// draft; Backspace on an empty draft removes the last tag.
const props = defineProps<{
  modelValue: string[];
  placeholder?: string;
  disabled?: boolean;
  bare?: boolean;
  label?: string;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: string[]): void }>();

const draft = ref("");
const input = ref<HTMLInputElement | null>(null);

function commit() {
  const v = draft.value.trim();
  if (!v) return;
  emit("update:modelValue", [...props.modelValue, v]);
  draft.value = "";
}

function removeAt(i: number) {
  emit(
    "update:modelValue",
    props.modelValue.filter((_, idx) => idx !== i)
  );
}

function onKey(e: KeyboardEvent) {
  if (e.key === "Enter" || e.key === ",") {
    e.preventDefault();
    commit();
  } else if (e.key === "Backspace" && draft.value === "" && props.modelValue.length) {
    e.preventDefault();
    removeAt(props.modelValue.length - 1);
  }
}
</script>

<template>
  <div class="tag-input field" :class="{ 'field--bare': bare }" @click="input?.focus()">
    <span v-for="(t, i) in modelValue" :key="`${t}-${i}`" class="tag reveal-host">
      <span class="tag__text mono">{{ t }}</span>
      <button
        v-if="!disabled"
        type="button"
        class="tag__remove reveal"
        :aria-label="`移除 ${t}`"
        @click.stop="removeAt(i)"
      >
        <AppIcon name="x" />
      </button>
    </span>
    <input
      ref="input"
      v-model="draft"
      class="tag-input__entry mono"
      type="text"
      :placeholder="modelValue.length ? '' : placeholder"
      :disabled="disabled"
      :aria-label="label"
      spellcheck="false"
      autocomplete="off"
      @keydown="onKey"
      @blur="commit"
    />
  </div>
</template>

<style scoped>
.tag-input {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--s1);
  height: auto;
  min-height: var(--control-h);
  padding: var(--s1) var(--s2) var(--s1) var(--s3);
  cursor: text;
}

.tag {
  display: inline-flex;
  align-items: center;
  gap: var(--s1);
  height: var(--control-h-sm);
  padding: 0 var(--s2) 0 var(--s3);
  border-radius: var(--r-sm);
  background: var(--bg-fill);
  color: var(--text);
  transition: background-color var(--dur-fast) var(--ease);
}

.tag:hover {
  background: var(--bg-active);
}

.tag__text {
  max-width: 240px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tag__remove {
  display: inline-grid;
  place-items: center;
  width: var(--icon-frame);
  height: var(--icon-frame);
  border-radius: 50%;
  color: var(--text-2);
}

.tag__remove:hover {
  color: var(--text);
  background: var(--bg-hover);
}

.tag-input__entry {
  flex: 1;
  min-width: 120px;
  height: 28px;
  border: 0;
  background: transparent;
  font-size: 14px;
  outline: none;
}
</style>
