<script setup lang="ts">
import AppProgress from "./AppProgress.vue";

withDefaults(
  defineProps<{
    label: string;
    detail?: string;
    value?: number;
    indeterminate?: boolean;
  }>(),
  { value: 0 }
);
</script>

<template>
  <div class="transfer" role="status">
    <div class="transfer__head">
      <span class="transfer__label">{{ label }}</span>
      <span v-if="!indeterminate" class="transfer__pct">{{ Math.round(value) }}%</span>
    </div>
    <AppProgress :value="value" :indeterminate="indeterminate" :label="label" />
    <div v-if="detail" class="transfer__detail">{{ detail }}</div>
  </div>
</template>

<style scoped>
.transfer {
  position: fixed;
  inset-inline-start: var(--s4);
  inset-block-end: calc(2.25rem + var(--s3));
  z-index: 8000;
  display: flex;
  flex-direction: column;
  gap: var(--s2);
  width: min(320px, calc(100vw - 2rem));
  padding: var(--s3);
  border-radius: var(--r-lg);
  border: 1px solid var(--border-subtle);
  background: var(--bg-elevated);
  box-shadow: var(--shadow-float);
}

.transfer__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s2);
}

.transfer__label {
  font-size: var(--fs-sm);
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.transfer__pct {
  font-size: var(--fs-xs);
  font-variant-numeric: tabular-nums;
  color: var(--text-2);
  flex: none;
}

.transfer__detail {
  font-size: var(--fs-xs);
  font-variant-numeric: tabular-nums;
  color: var(--text-2);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
