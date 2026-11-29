<script setup lang="ts">
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    value?: number;
    indeterminate?: boolean;
    label?: string;
  }>(),
  { value: 0, label: "进度" }
);

const clamped = computed(() => Math.max(0, Math.min(100, props.value)));
</script>

<template>
  <progress
    class="progress"
    :value="indeterminate ? undefined : clamped"
    max="100"
    :aria-label="label"
  />
</template>

<style scoped>
.progress {
  appearance: none;
  -webkit-appearance: none;
  display: block;
  width: 100%;
  height: 6px;
  border: 0 solid;
  border-radius: 999px;
  background: var(--bg-fill-active);
  overflow: clip;
  container-type: inline-size;
  --progress-bar-indeterminate-size: 32%;
  --progress-bar-indeterminate-duration: 1.4s;
}

@media (prefers-reduced-motion: reduce) {
  .progress {
    --progress-bar-indeterminate-duration: 10s;
  }
}

.progress::-webkit-progress-bar {
  background: transparent;
}

.progress::-webkit-progress-value {
  background: var(--accent);
  border-radius: 999px;
  transition: inline-size var(--dur) var(--ease);
}

.progress::-moz-progress-bar {
  background: var(--accent);
  border-radius: 999px;
  transition: inline-size var(--dur) var(--ease);
}

.progress:indeterminate {
  --progress-bar-animation: progress-bar-indeterminate var(--progress-bar-indeterminate-duration) infinite linear;
}

.progress:indeterminate::-webkit-progress-value {
  animation: var(--progress-bar-animation, revert-rule);
}

.progress:indeterminate::-moz-progress-bar {
  animation: var(--progress-bar-animation, revert-rule);
}

@keyframes progress-bar-indeterminate {
  from,
  to {
    inline-size: var(--progress-bar-indeterminate-size);
    margin-right: auto;
  }
  from {
    translate: -100%;
  }
  to {
    translate: 100cqi;
  }
}
</style>
