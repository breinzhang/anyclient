<script setup lang="ts">
import { computed, provide, useId } from "vue";
import AppIcon from "./AppIcon.vue";
import { FIELD_CTX } from "../../lib/fieldContext";

const props = withDefaults(
  defineProps<{
    label: string;
    hint?: string;
    error?: string;
    required?: boolean;
    stacked?: boolean;
  }>(),
  { required: false, stacked: false }
);

const fieldId = useId();
const hintId = useId();
const errorId = useId();

const describedBy = computed(() => {
  const ids: string[] = [];
  if (props.hint) ids.push(hintId);
  if (props.error) ids.push(errorId);
  return ids.length ? ids.join(" ") : undefined;
});

const invalid = computed(() => !!props.error);

provide(FIELD_CTX, { id: fieldId, describedBy, invalid });
</script>

<template>
  <div class="form-row" :class="{ 'form-row--stacked': stacked }">
    <label :for="fieldId" class="form-row__label">
      <span>{{ label }}</span>
      <span v-if="required" class="form-row__req" aria-hidden="true">*</span>
    </label>
    <div class="form-row__body">
      <div class="form-row__control">
        <slot :id="fieldId" :described-by="describedBy" />
      </div>
      <p v-if="hint" :id="hintId" class="form-row__hint">{{ hint }}</p>
      <p v-if="error" :id="errorId" class="form-row__error">
        <AppIcon name="alert" :size="14" />
        <span>{{ error }}</span>
      </p>
    </div>
  </div>
</template>

<style scoped>
.form-row {
  display: grid;
  grid-template-columns: 112px minmax(0, 1fr);
  align-items: start;
  column-gap: var(--s3);
}

.form-row--stacked {
  grid-template-columns: minmax(0, 1fr);
  row-gap: var(--s1);
}

.form-row__label {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  min-block-size: var(--control-h);
  font-size: var(--fs-sm);
  font-weight: 500;
  line-height: 1.4;
  color: var(--text-2);
  cursor: pointer;
}

.form-row--stacked .form-row__label {
  min-block-size: auto;
}

.form-row__req {
  color: var(--danger);
}

.form-row__body {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.form-row__control {
  display: flex;
  align-items: center;
  gap: var(--s2);
  min-width: 0;
}

.form-row__hint {
  font-size: var(--fs-xs);
  color: var(--text-3);
  line-height: 1.4;
}

.form-row__error {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: var(--fs-xs);
  color: var(--danger);
  line-height: 1.4;
}
</style>
