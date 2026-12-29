<script setup lang="ts">
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppSelect from "./ui/AppSelect.vue";
import AppSegmented from "./ui/AppSegmented.vue";
import { blankCondition, enumOptions, fieldType, initialValues, isList, operators, type Group, type Field } from "../lib/mysqlQuery";

const props = defineProps<{ group: Group; fields: Field[]; depth: number }>();
defineEmits<{ remove: [] }>();
const logicOptions = [{ label: "全部满足 AND", value: "AND" }, { label: "任一满足 OR", value: "OR" }];
function field(name: string) {
  return props.fields.find(f => f.name === name);
}
function listValues(event: Event) {
  return (event.target as HTMLTextAreaElement).value.split(/[,，\t\n]/).map(v => v.trim()).filter(Boolean);
}
</script>

<template>
  <div class="conditions" :class="{ nested: depth }">
    <div class="group-head">
      <AppSegmented v-model="group.logic" :options="logicOptions" label="组内逻辑" />
      <AppButton size="sm" variant="ghost" icon="plus" @click="group.children.push(blankCondition())">添加条件</AppButton>
      <AppButton v-if="depth < 15" size="sm" variant="ghost" icon="plus"
        @click="group.children.push({ logic: 'OR', children: [blankCondition(), blankCondition()] })">添加组</AppButton>
      <AppIconButton v-if="depth" icon="x" label="移除条件组" size="sm" @click="$emit('remove')" />
    </div>
    <template v-for="(node, i) of group.children" :key="i">
      <MySQLFilterGroup v-if="'children' in node" :group="node" :fields="fields" :depth="depth + 1"
        @remove="group.children.splice(i, 1)" />
      <div v-else class="condition">
        <span class="logic mono">{{ i ? group.logic : "条件" }}</span>
        <AppSelect v-model="node.column" size="sm" label="筛选列" placeholder="选择字段" :searchable="fields.length > 10"
          :options="fields.map(f => ({ label: f.name, value: f.name }))"
          @update:model-value="node.values = initialValues(node.op)" />
        <AppSelect v-model="node.op" size="sm" label="比较符" :options="operators"
          @update:model-value="op => node.values = initialValues(op)" />
        <div class="values">
          <textarea v-if="isList(node.op)" :key="node.column + node.op" class="field field--sm" rows="1"
            aria-label="集合值" placeholder="粘贴多个值，用逗号或换行分隔"
            :value="node.values.join(', ')" @change="node.values = listValues($event)" />
          <template v-else v-for="(_, j) in node.values" :key="j">
            <span v-if="j">至</span>
            <AppSelect v-if="fieldType(field(node.column), node.op) === 'enum'" v-model="node.values[j]"
              :options="enumOptions(field(node.column))" size="sm" :label="j ? '结束值' : '筛选值'" />
            <input v-else class="field field--sm" :aria-label="j ? '结束值' : '筛选值'"
              :type="fieldType(field(node.column), node.op)" step="any" :value="node.values[j]"
              :placeholder="node.op.endsWith('LIKE') ? '支持 % 和 _ 通配符' : '筛选值'"
              @input="node.values[j] = ($event.target as HTMLInputElement).value" />
          </template>
        </div>
        <AppIconButton label="移除条件" icon="x" size="sm" @click="group.children.splice(i, 1)" />
      </div>
    </template>
  </div>
</template>

<style scoped>
.conditions { display: grid; gap: var(--s2); }
.nested { border-inline-start: 2px solid var(--accent); padding-inline-start: var(--s3); margin-inline-start: var(--s3); }
.group-head, .values { display: flex; gap: var(--s2); align-items: center; }
.group-head { flex-wrap: wrap; }
.group-head .icon-btn { margin-left: auto; }
.condition { display: grid; gap: var(--s2); grid-template-columns: 38px minmax(110px, 1fr) 148px minmax(175px, 2fr) auto; align-items: center; }
.logic { font-size: var(--fs-xs); color: var(--text-2); }
.values > :is(input, .select, textarea) { min-width: 0; width: 100%; flex: 1; }
.values textarea { resize: vertical; padding-block: 5px; }
</style>
