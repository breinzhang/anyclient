<script setup lang="ts">
// Horizontal form row: label column on the left, control on the right.
// Labels are set in the secondary colour — the value is what matters.
defineProps<{ label: string }>();
</script>

<template>
  <div class="form-row">
    <span class="form-row__label">{{ label }}</span>
    <div class="form-row__control">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.form-row {
  display: grid;
  grid-template-columns: 120px minmax(0, 1fr);
  align-items: center;
  column-gap: var(--s4);
}

.form-row__label {
  font-size: 14px;
  line-height: 24px;
  color: var(--text-2);
}

.form-row__control {
  display: flex;
  align-items: center;
  gap: var(--s3);
  min-width: 0;
}
</style>
