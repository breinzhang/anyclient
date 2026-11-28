<script setup lang="ts">
// Slim progress line for transfers and batch writes.
withDefaults(
  defineProps<{
    /** 0–100; omit together with `indeterminate` for a looping bar. */
    value?: number;
    indeterminate?: boolean;
  }>(),
  { value: 0 }
);
</script>

<template>
  <div
    class="progress"
    :class="{ 'is-indeterminate': indeterminate }"
    role="progressbar"
    :aria-valuenow="indeterminate ? undefined : Math.round(value)"
    aria-valuemin="0"
    aria-valuemax="100"
  >
    <div class="progress__bar" :style="{ width: indeterminate ? '40%' : `${Math.max(0, Math.min(100, value))}%` }" />
  </div>
</template>

<style scoped>
.progress {
  position: relative;
  width: 100%;
  height: var(--s2);
  border-radius: var(--r-sm);
  background: var(--bg-fill);
  overflow: hidden;
}

html.dark .progress {
  background: rgba(255, 255, 255, 0.12);
}

.progress__bar {
  height: 100%;
  border-radius: inherit;
  background: var(--accent);
  transition: width var(--dur) var(--ease);
}

.is-indeterminate .progress__bar {
  animation: progress-slide 1.2s var(--ease) infinite;
}

@keyframes progress-slide {
  from {
    transform: translateX(-110%);
  }
  to {
    transform: translateX(260%);
  }
}
</style>
