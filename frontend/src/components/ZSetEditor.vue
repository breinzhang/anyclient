<script setup lang="ts">
import AppInput from "./ui/AppInput.vue";
import AppNumberInput from "./ui/AppNumberInput.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppButton from "./ui/AppButton.vue";

// member → score rows for a Redis sorted set. Rows are mutated in place so a
// deep watch on the model is enough for the host to notice edits.
defineProps<{
  modelValue: { member: string; score: number }[];
  memberWidth?: string;
  readonly?: boolean;
  disabled?: boolean;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: { member: string; score: number }[]): void }>();
</script>

<template>
  <div class="kv-rows">
    <div v-for="(row, i) in modelValue" :key="i" class="kv-row reveal-host">
      <AppInput
        v-model="row.member"
        bare
        mono
        class="zset-editor__member"
        :style="{ flexBasis: memberWidth ?? '240px' }"
        placeholder="成员"
        aria-label="成员"
        :readonly="readonly"
        :disabled="disabled"
      />
      <AppNumberInput
        v-model="row.score"
        bare
        mono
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
        label="删除成员"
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
      @click="emit('update:modelValue', [...modelValue, { member: '', score: 0 }])"
    >
      成员
    </AppButton>
  </div>
</template>

<style scoped>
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
