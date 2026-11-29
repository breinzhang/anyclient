<script setup lang="ts">
import { computed, ref } from "vue";
import AppInput from "./ui/AppInput.vue";
import AppSelect, { type SelectOption } from "./ui/AppSelect.vue";
import AppSwitch from "./ui/AppSwitch.vue";
import AppTagInput from "./ui/AppTagInput.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppButton from "./ui/AppButton.vue";
import type { FormAttr } from "../../bindings/github.com/brein/awstool/internal/itemedit/models";

const props = withDefaults(
  defineProps<{
    attr: FormAttr;
    hashKey?: string;
    rangeKey?: string;
    showName?: boolean;
    level?: number;
    readonly?: boolean;
  }>(),
  { showName: true, level: 0, readonly: false }
);

const emit = defineEmits<{ (e: "remove"): void }>();

const typeOptions: SelectOption[] = [
  { label: "String (S)", value: "S" },
  { label: "Number (N)", value: "N" },
  { label: "Binary (B)", value: "B" },
  { label: "Boolean (BOOL)", value: "BOOL" },
  { label: "Null (NULL)", value: "NULL" },
  { label: "List (L)", value: "L" },
  { label: "Map (M)", value: "M" },
  { label: "String Set (SS)", value: "SS" },
  { label: "Number Set (NS)", value: "NS" },
  { label: "Binary Set (BS)", value: "BS" },
];

const isKey = computed(() => {
  if (props.hashKey && props.attr.name === props.hashKey) return "hash";
  if (props.rangeKey && props.attr.name === props.rangeKey) return "range";
  return null;
});

const setSuggestion = computed(() => {
  if (props.attr.type !== "L") return null;
  const kids = props.attr.children ?? [];
  if (kids.length === 0) return null;
  const first = kids[0].type;
  if (!["S", "N", "B"].includes(first)) return null;
  if (!kids.every((c) => c.type === first)) return null;
  return first === "S" ? "SS" : first === "N" ? "NS" : "BS";
});

function convertToSet() {
  const target = setSuggestion.value;
  if (!target) return;
  const kids = props.attr.children ?? [];
  props.attr.type = target;
  props.attr.value = kids.map((c) => (typeof c.value === "string" ? c.value : String(c.value)));
  props.attr.children = undefined;
}

function blankChild(name = ""): FormAttr {
  return { name, type: "S", value: "" };
}

function onTypeChange(t: string) {
  props.attr.type = t;
  props.attr.children = undefined;
  switch (t) {
    case "BOOL":
      props.attr.value = false;
      break;
    case "NULL":
      props.attr.value = null;
      break;
    case "L":
      props.attr.value = null;
      props.attr.children = [];
      break;
    case "M":
      props.attr.value = null;
      props.attr.children = [blankChild()];
      break;
    case "SS":
    case "NS":
    case "BS":
      props.attr.value = [];
      break;
    default:
      props.attr.value = "";
  }
}

const fileInput = ref<HTMLInputElement | null>(null);

function pickFile() {
  fileInput.value?.click();
}

function onFileChosen(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    const result = String(reader.result ?? "");
    props.attr.value = result.includes(",") ? result.slice(result.indexOf(",") + 1) : result;
  };
  reader.readAsDataURL(file);
  input.value = "";
}

const b64Size = computed(() => {
  if (props.attr.type !== "B") return "";
  const s = typeof props.attr.value === "string" ? props.attr.value : "";
  if (!s) return "";
  const bytes = Math.floor((s.length * 3) / 4);
  return bytes < 1024 ? `${bytes} B` : `${(bytes / 1024).toFixed(1)} KB`;
});

const isSet = computed(() => ["SS", "NS", "BS"].includes(props.attr.type));
const isContainer = computed(() => props.attr.type === "L" || props.attr.type === "M");
const isList = computed(() => props.attr.type === "L");
</script>

<template>
  <div class="attr" :class="{ 'is-nested': level > 0 }">
    <div class="attr__line reveal-host">
      <span v-if="showName" class="attr__key-slot">
        <span v-if="isKey" class="badge badge--mono" :class="isKey === 'hash' ? 'badge--pk' : 'badge--sk'" :title="isKey === 'hash' ? '分区键' : '排序键'">
          {{ isKey === "hash" ? "PK" : "SK" }}
        </span>
      </span>

      <AppInput
        v-if="showName"
        v-model="attr.name"
        bare
        mono
        size="sm"
        class="attr__name"
        placeholder="属性名"
        :disabled="isKey !== null || readonly"
        :aria-label="isKey === 'hash' ? '分区键' : isKey === 'range' ? '排序键' : '属性名'"
      />
      <AppSelect
        :model-value="attr.type"
        :options="typeOptions"
        size="sm"
        class="attr__type"
        label="属性类型"
        bare
        :disabled="readonly"
        @update:model-value="onTypeChange"
      />

      <AppInput
        v-if="attr.type === 'S' || attr.type === 'N'"
        v-model="attr.value as string"
        bare
        size="sm"
        class="grow"
        :mono="attr.type === 'N'"
        :placeholder="attr.type === 'N' ? '0' : '文本'"
        :disabled="readonly"
        aria-label="属性值"
      />
      <template v-else-if="attr.type === 'B'">
        <AppInput v-model="attr.value as string" bare mono size="sm" class="grow" placeholder="base64" :disabled="readonly" aria-label="属性值" />
        <span v-if="b64Size" class="attr__size t-2">{{ b64Size }}</span>
        <AppButton v-if="!readonly" size="sm" @click="pickFile">选择文件</AppButton>
        <input ref="fileInput" type="file" hidden @change="onFileChosen" />
      </template>
      <AppSwitch v-else-if="attr.type === 'BOOL'" v-model="attr.value as boolean" label="布尔值" :disabled="readonly" />
      <span v-else-if="attr.type === 'NULL'" class="attr__null badge badge--mono">NULL</span>
      <AppTagInput
        v-else-if="isSet"
        v-model="attr.value as string[]"
        bare
        class="grow"
        :placeholder="attr.type === 'SS' ? '输入后回车' : '0'"
        label="集合成员"
        :disabled="readonly"
      />
      <template v-else-if="isContainer">
        <AppButton v-if="setSuggestion && !readonly" size="sm" variant="ghost" @click="convertToSet">
          转为 {{ setSuggestion }}
        </AppButton>
        <AppButton v-if="!readonly" size="sm" variant="secondary" icon="plus" @click="attr.children?.push(blankChild())">
          {{ isList ? "元素" : "属性" }}
        </AppButton>
      </template>

      <AppIconButton
        v-if="(level > 0 || showName) && !readonly && isKey === null"
        icon="x"
        variant="danger"
        label="删除属性"
        size="sm"
        class="row-action"
        @click="emit('remove')"
      />
    </div>

    <div v-if="isContainer && attr.children" class="attr__children">
      <FormAttrRow
        v-for="(child, i) in attr.children"
        :key="i"
        :attr="child"
        :hash-key="attr.type === 'M' ? hashKey : ''"
        :range-key="attr.type === 'M' ? rangeKey : ''"
        :show-name="attr.type === 'M'"
        :level="level + 1"
        :readonly="readonly"
        @remove="attr.children?.splice(i, 1)"
      />
      <div v-if="attr.children.length === 0" class="attr__empty t-3 mono">空容器 []</div>
    </div>
  </div>
</template>

<style scoped>
.attr {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.attr__line {
  display: flex;
  align-items: center;
  gap: var(--s2);
  min-block-size: var(--control-h-sm);
}

.attr__children {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-inline-start: var(--s4);
  padding-inline-start: var(--s3);
  border-inline-start: 2px solid var(--border-subtle);
}

.attr__key-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  flex: none;
}

.attr__name {
  width: 176px;
  flex: none;
}

.attr__type {
  width: 164px;
  flex: none;
}

.grow {
  flex: 1;
  min-width: 0;
}

.attr__size {
  font-size: var(--fs-xs);
  white-space: nowrap;
}

.attr__null {
  margin-inline-end: auto;
}

.attr__empty {
  font-size: var(--fs-xs);
  padding: 2px var(--s2);
}
</style>
