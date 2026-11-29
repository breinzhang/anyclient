<script setup lang="ts">
import { ref } from "vue";
import AppIcon from "./AppIcon.vue";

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
    if (e.isComposing || e.keyCode === 229) return;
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
    <span v-for="(t, i) in modelValue" :key="`${t}-${i}`" class="tag">
      <span class="tag__text mono">{{ t }}</span>
      <button
        v-if="!disabled"
        type="button"
        class="tag__remove"
        :aria-label="`移除 ${t}`"
        @click.stop="removeAt(i)"
      >
        <AppIcon name="x" :size="12" />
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
      autocorrect="off"
      autocapitalize="none"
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
  gap: 4px;
  min-block-size: var(--control-h);
  padding: 3px var(--s2);
  cursor: text;
}

.tag {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-block-size: 1.5rem;
  padding: 0 4px 0 8px;
  border-radius: var(--r-xs);
  border: 1px solid var(--border-subtle);
  background: var(--bg-fill);
  color: var(--text);
}

.tag__text {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--fs-xs);
}

.tag__remove {
  display: inline-grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: var(--r-xs);
  color: var(--text-2);
  transition:
    color var(--dur-fast) var(--ease),
    background-color var(--dur-fast) var(--ease);
}

.tag__remove:hover {
  color: var(--danger);
  background: var(--danger-soft);
}

.tag-input__entry {
  flex: 1;
  min-width: 96px;
  min-block-size: 24px;
  border: 0;
  background: transparent;
  font-size: var(--fs-sm);
  outline: none;
}
</style>
