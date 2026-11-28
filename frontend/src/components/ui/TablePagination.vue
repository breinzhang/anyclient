<script setup lang="ts">
import { computed } from "vue";
import AppIconButton from "./AppIconButton.vue";
import AppSelect, { type SelectOption } from "./AppSelect.vue";

const props = withDefaults(
  defineProps<{
    pageSize: number;
    pageSizeOptions?: number[];
    page: number;
    rowCount: number;
    extraInfo?: string;
    canPrev: boolean;
    canNext: boolean;
    loading?: boolean;
  }>(),
  { pageSizeOptions: () => [10, 25, 50, 100, 200] }
);

const emit = defineEmits<{
  (e: "update:pageSize", v: number): void;
  (e: "prev"): void;
  (e: "next"): void;
}>();

const sizeOptions = computed<SelectOption[]>(() =>
  props.pageSizeOptions.map((n) => ({ label: `${n} 条`, value: String(n) }))
);

function onSizeChange(v: string) {
  const n = Number(v);
  if (Number.isFinite(n) && n > 0 && n !== props.pageSize) {
    emit("update:pageSize", n);
  }
}
</script>

<template>
  <footer class="t-pager">
    <span class="t-pager__summary">
      本页 {{ rowCount }} 条
      <template v-if="extraInfo"> · {{ extraInfo }}</template>
    </span>
    <div class="t-pager__controls">
      <span class="t-pager__label">每页</span>
      <AppSelect
        :model-value="String(pageSize)"
        :options="sizeOptions"
        size="sm"
        class="t-pager__size"
        label="每页显示行数"
        :disabled="loading"
        @update:model-value="onSizeChange"
      />
      <span class="t-pager__page">第 {{ page }} 页</span>
      <AppIconButton icon="arrowLeft" label="上一页" size="sm" :disabled="!canPrev || loading" @click="emit('prev')" />
      <AppIconButton icon="arrowRight" label="下一页" size="sm" :disabled="!canNext || loading" @click="emit('next')" />
    </div>
  </footer>
</template>

<style scoped>
.t-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s4);
  flex: none;
  padding-top: var(--s3);
  font-size: 13px;
  color: var(--text-2);
}

.t-pager__summary {
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.t-pager__controls {
  display: flex;
  align-items: center;
  gap: var(--s2);
}

.t-pager__label {
  white-space: nowrap;
}

.t-pager__size {
  width: 92px;
  flex: none;
}

.t-pager__page {
  min-width: 52px;
  text-align: center;
  font-variant-numeric: tabular-nums;
  padding: 0 var(--s1);
}
</style>
