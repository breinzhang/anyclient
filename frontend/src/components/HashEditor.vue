<script setup lang="ts">
import AppInput from "./ui/AppInput.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppButton from "./ui/AppButton.vue";

// field → value rows for a Redis hash. Rows are mutated in place so a deep
// watch on the model is enough for the host to notice edits.
defineProps<{
  modelValue: { field: string; value: string }[];
  fieldWidth?: string;
  readonly?: boolean;
  disabled?: boolean;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: { field: string; value: string }[]): void }>();
</script>

<template>
  <div class="kv-rows">
    <div v-for="(row, i) in modelValue" :key="i" class="kv-row reveal-host">
      <AppInput
        v-model="row.field"
        bare
        mono
        class="hash-editor__field"
        :style="{ flexBasis: fieldWidth ?? '240px' }"
        placeholder="字段"
        aria-label="字段"
        :readonly="readonly"
        :disabled="disabled"
      />
      <AppInput v-model="row.value" bare mono class="grow" placeholder="值" aria-label="值" :readonly="readonly" :disabled="disabled" />
      <AppIconButton
        v-if="!readonly"
        icon="x"
        label="删除字段"
        size="sm"
        class="reveal"
        :disabled="disabled"
        @click="emit('update:modelValue', modelValue.filter((_, idx) => idx !== i))"
      />
    </div>
    <AppButton
      v-if="!readonly"
      variant="ghost"
      size="sm"
      icon="plus"
      class="kv-add"
      :disabled="disabled"
      @click="emit('update:modelValue', [...modelValue, { field: '', value: '' }])"
    >
      字段
    </AppButton>
  </div>
</template>

<style scoped>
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
