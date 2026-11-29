<script setup lang="ts">
import { computed } from "vue";
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppButton from "./ui/AppButton.vue";
import { useSplitWidth } from "../lib/useSplitWidth";

const props = defineProps<{
  modelValue: { member: string; score: number }[];
  memberWidth?: string;
  readonly?: boolean;
  disabled?: boolean;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: { member: string; score: number }[]): void }>();

const defaultW = computed(() => {
  const n = props.memberWidth ? parseInt(props.memberWidth, 10) : 220;
  return Number.isFinite(n) && n > 0 ? n : 220;
});

const { width: colWidth, dragging: resizingCol, onResizeStart, resetWidth } = useSplitWidth(
  "colw.redis.zset",
  defaultW.value,
  120,
  600
);

const activeMemberWidth = computed(() => `${colWidth.value}px`);
</script>

<template>
  <div class="kv-rows">
    <div v-if="modelValue.length > 0" class="kv-header">
      <span class="kv-header__key" :style="{ flexBasis: activeMemberWidth }">成员 (Member)</span>
      <span
        class="kv-col-resizer"
        :class="{ 'is-dragging': resizingCol }"
        role="separator"
        aria-orientation="vertical"
        aria-label="调整成员列宽"
        title="拖拽调整列宽，双击重置"
        @pointerdown="onResizeStart"
        @dblclick="resetWidth"
      />
      <span class="kv-header__val">分数 (Score)</span>
    </div>
    <div v-for="(row, i) in modelValue" :key="i" class="kv-row reveal-host">
      <AppInput
        v-model="row.member"
        bare
        mono
        size="sm"
        class="zset-editor__member"
        :style="{ flexBasis: activeMemberWidth }"
        placeholder="成员"
        aria-label="成员"
        :readonly="readonly"
        :disabled="disabled"
      />
      <AppNumberInput
        v-model="row.score"
        bare
        mono
        size="sm"
        class="grow"
        placeholder="分数"
        aria-label="分数"
        :step="1"
        :precision="6"
        :disabled="disabled"
      />
      <AppIconButton
        v-if="!readonly"
        icon="x"
        variant="danger"
        label="删除成员"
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
      @click="emit('update:modelValue', [...modelValue, { member: '', score: 0 }])"
    >
      添加成员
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

.zset-editor__member {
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
