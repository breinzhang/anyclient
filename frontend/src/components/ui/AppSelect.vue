<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import Popover from "./Popover.vue";
import AppIcon from "./AppIcon.vue";

// Single-choice select. The trigger is a .field so it lines up with inputs;
// the list is a Popover, opened below or above depending on room.
export interface SelectOption {
  label: string;
  value: string;
}

const props = withDefaults(
  defineProps<{
    modelValue: string | null;
    options: ReadonlyArray<SelectOption>;
    placeholder?: string;
    disabled?: boolean;
    searchable?: boolean;
    size?: "md" | "sm";
    mono?: boolean;
    bare?: boolean;
    label?: string;
  }>(),
  { placeholder: "选择", size: "md" }
);

const emit = defineEmits<{ (e: "update:modelValue", v: string): void }>();

const trigger = ref<HTMLButtonElement | null>(null);
const listEl = ref<HTMLUListElement | null>(null);
const searchEl = ref<HTMLInputElement | null>(null);
const open = ref(false);
const query = ref("");
const active = ref(-1);

const selected = computed(() => props.options.find((o) => o.value === props.modelValue) ?? null);

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase();
  if (!q || !props.searchable) return props.options;
  return props.options.filter((o) => o.label.toLowerCase().includes(q));
});

// Keep the highlighted row on a real option after the list changes.
watch(filtered, (list) => {
  if (active.value >= list.length) active.value = list.length - 1;
});

function choose(v: string) {
  emit("update:modelValue", v);
  close(true);
}

function close(refocus: boolean) {
  open.value = false;
  if (refocus) trigger.value?.focus();
}

async function show() {
  if (props.disabled) return;
  query.value = "";
  active.value = Math.max(0, filtered.value.findIndex((o) => o.value === props.modelValue));
  open.value = true;
}

/** Called once the list is on screen — focusing earlier silently fails. */
function focusList() {
  (props.searchable ? searchEl.value : listEl.value)?.focus();
}

function onTriggerKey(e: KeyboardEvent) {
  switch (e.key) {
    case "Enter":
    case " ":
    case "ArrowDown":
    case "ArrowUp":
      if (!open.value) {
        e.preventDefault();
        void show();
      }
  }
}

function move(dir: 1 | -1) {
  const n = filtered.value.length;
  if (n === 0) return;
  active.value = (active.value + dir + n) % n;
  void nextTick(() => {
    listEl.value
      ?.querySelectorAll<HTMLElement>('[role="option"]')
      [active.value]?.scrollIntoView({ block: "nearest" });
  });
}

function onListKey(e: KeyboardEvent) {
  switch (e.key) {
    case "ArrowDown":
      e.preventDefault();
      move(1);
      break;
    case "ArrowUp":
      e.preventDefault();
      move(-1);
      break;
    case "Home":
      e.preventDefault();
      active.value = 0;
      break;
    case "End":
      e.preventDefault();
      active.value = filtered.value.length - 1;
      break;
    case "Enter":
      e.preventDefault();
      pickActive();
      break;
  }
}

function pickActive() {
  const opt = filtered.value[active.value];
  if (opt) choose(opt.value);
}

function onDismiss(reason: "press" | "escape" | "focus") {
  close(reason !== "press");
}
</script>

<template>
  <div class="select" :class="{ 'is-open': open }">
    <button
      ref="trigger"
      type="button"
      class="field select__trigger"
      :class="[`field--${size}`, { mono, 'field--bare': bare }]"
      role="combobox"
      :aria-expanded="open"
      aria-haspopup="listbox"
      :aria-label="label"
      :disabled="disabled"
      @click="open ? close(true) : show()"
      @keydown="onTriggerKey"
    >
      <span class="select__value" :class="{ 'is-placeholder': !selected }">
        {{ selected?.label ?? placeholder }}
      </span>
      <AppIcon name="chevronDown" class="select__chevron" :size="16" />
    </button>

    <Popover
      v-model:open="open"
      :anchor="trigger"
      match-width
      @dismiss="onDismiss"
      @placed="focusList"
    >
      <div class="select__panel">
        <div v-if="searchable" class="select__search">
          <input
            ref="searchEl"
            v-model="query"
            type="text"
            class="field field--sm select__search-input"
            placeholder="搜索"
            aria-label="搜索"
            spellcheck="false"
            @keydown="onListKey"
          />
        </div>
        <ul ref="listEl" class="select__list" role="listbox" tabindex="-1" @keydown="onListKey">
          <li
            v-for="(o, i) in filtered"
            :key="o.value"
            class="select__option"
            :class="{ 'is-active': i === active, 'is-selected': o.value === modelValue }"
            role="option"
            :aria-selected="o.value === modelValue"
            :data-index="i"
            @mousemove="active = i"
            @click="choose(o.value)"
          >
            <span class="select__option-label">{{ o.label }}</span>
            <AppIcon v-if="o.value === modelValue" name="check" :size="16" class="select__tick" />
          </li>
          <li v-if="filtered.length === 0" class="select__empty">无匹配项</li>
        </ul>
      </div>
    </Popover>
  </div>
</template>

<style scoped>
.select {
  position: relative;
  width: 100%;
  min-width: 0;
}

.select__trigger {
  display: flex;
  align-items: center;
  gap: var(--s3);
  text-align: left;
  cursor: default;
}

.select__trigger:focus {
  outline: none;
}

.select__value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.select__value.is-placeholder {
  color: var(--text-2);
}

.select__chevron {
  color: var(--text-2);
  transition: transform var(--dur-fast) var(--ease);
}

.select.is-open .select__chevron {
  transform: rotate(180deg);
}

.select__panel {
  padding: var(--s2);
}

.select__search {
  padding: var(--s1) var(--s1) var(--s2);
}

.select__list {
  max-height: 304px;
  overflow-y: auto;
  outline: none;
}

.select__option {
  display: flex;
  align-items: center;
  gap: var(--s3);
  height: var(--control-h);
  padding: 0 var(--s3);
  border-radius: var(--r-sm);
  font-size: 14px;
  cursor: default;
}

.select__option.is-active {
  background: var(--bg-hover);
}

.select__option-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.select__tick {
  color: var(--accent);
}

.select__empty {
  padding: var(--s3);
  font-size: 14px;
  color: var(--text-2);
}
</style>
