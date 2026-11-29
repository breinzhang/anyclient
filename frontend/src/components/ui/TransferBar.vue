<script setup lang="ts">
// Floating progress pill for transfers and batch writes; only mounted while
// something is in flight.
import AppProgress from "./AppProgress.vue";

withDefaults(
  defineProps<{
    label: string;
    value?: number;
    indeterminate?: boolean;
  }>(),
  { value: 0 }
);
</script>

<template>
  <div class="transfer" role="status">
    <span class="transfer__label">{{ label }}</span>
    <AppProgress :value="value" :indeterminate="indeterminate" class="transfer__bar" />
  </div>
</template>

<style scoped>
/* Bottom-left of the content area, clear of both the pager and the toasts. */
.transfer {
  position: fixed;
  left: var(--s6);
  bottom: calc(40px + var(--s4));
  z-index: 9000;
  display: flex;
  flex-direction: column;
  gap: var(--s3);
  width: 320px;
  padding: var(--s4) var(--s5);
  border-radius: var(--r-lg);
  background: var(--bg-menu);
  box-shadow: var(--shadow-float);
}

.transfer__label {
  font-size: 14px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
