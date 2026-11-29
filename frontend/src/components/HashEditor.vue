<script setup lang="ts">
import { computed } from "vue";
import AppInput from "./ui/AppInput.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppButton from "./ui/AppButton.vue";
import { useSplitWidth } from "../lib/useSplitWidth";

const props = defineProps<{
  modelValue: { field: string; value: string }[];
  fieldWidth?: string;
  readonly?: boolean;
  disabled?: boolean;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: { field: string; value: string }[]): void }>();

const defaultW = computed(() => {
  const n = props.fieldWidth ? parseInt(props.fieldWidth, 10) : 220;
  return Number.isFinite(n) && n > 0 ? n : 220;
});

const { width: colWidth, dragging: resizingCol, onResizeStart, resetWidth } = useSplitWidth(
  "colw.redis.hash",
  defaultW.value,
  120,
  600
);

const activeFieldWidth = computed(() => `${colWidth.value}px`);
</script>

<template>
  <div class="kv-rows">
    <div v-if="modelValue.length > 0" class="kv-header">
      <span class="kv-header__key" :style="{ flexBasis: activeFieldWidth }">字段 (Field)</span>
      <span
        class="kv-col-resizer"
        :class="{ 'is-dragging': resizingCol }"
        role="separator"
        aria-orientation="vertical"
        aria-label="调整字段列宽"
        title="拖拽调整列宽，双击重置"
        @pointerdown="onResizeStart"
        @dblclick="resetWidth"
      />
      <span class="kv-header__val">值 (Value)</span>
    </div>
    <div v-for="(row, i) in modelValue" :key="i" class="kv-row reveal-host">
      <AppInput
        v-model="row.field"
        bare
        mono
        size="sm"
        class="hash-editor__field"
        :style="{ flexBasis: activeFieldWidth }"
        placeholder="字段名"
        aria-label="字段"
        :readonly="readonly"
        :disabled="disabled"
      />
      <AppInput
        v-model="row.value"
        bare
        mono
        size="sm"
        class="grow"
        placeholder="值"
        aria-label="值"
        :readonly="readonly"
        :disabled="disabled"
      />
      <AppIconButton
        v-if="!readonly"
        icon="x"
        variant="danger"
        label="删除字段"
        size="sm"
        class="row-action"
        :disabled="disabled"
        @click="emit('update:modelValue', modelValue.filter((_, idx) => idx !== i))"
      />
    </div>
    <AppButton
      v-if="!readonly"
      variant="secondary"
      size="sm"
      icon="plus"
      class="kv-add"
      :disabled="disabled"
      @click="emit('update:modelValue', [...modelValue, { field: '', value: '' }])"
    >
      添加字段
    </AppButton>
  </div>
</template>

<style scoped>
.kv-header {
  display: flex;
  align-items: center;
  gap: 0;
  padding: 0 var(--s1);
  font-size: var(--fs-xs);
  font-weight: 600;
  color: var(--text-2);
}

.kv-header__key {
  flex: none;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kv-col-resizer {
  position: relative;
  width: var(--s2);
  height: 18px;
  flex: none;
  cursor: col-resize;
  touch-action: none;
  user-select: none;
}

.kv-col-resizer::after {
  content: "";
  position: absolute;
  inset-block: 2px;
  left: 50%;
  transform: translateX(-50%);
  width: 1px;
  background: var(--border);
  transition: background-color var(--dur-fast) var(--ease), width var(--dur-fast) var(--ease);
}

.kv-col-resizer:hover::after,
.kv-col-resizer.is-dragging::after {
  width: 2px;
  background: var(--accent);
}

.kv-header__val {
  flex: 1;
  min-width: 0;
}

.hash-editor__field {
  flex: none;
}

.grow {
  flex: 1;
  min-width: 0;
}

.kv-add {
  align-self: flex-start;
  margin-top: var(--s1);
}
</style>
