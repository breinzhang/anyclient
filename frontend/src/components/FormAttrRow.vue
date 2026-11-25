<script setup lang="ts">
import { computed, ref } from "vue";
import {
  NButton,
  NDynamicTags,
  NInput,
  NSelect,
  NSwitch,
  NTag,
} from "naive-ui";
import type { FormAttr } from "../../bindings/github.com/brein/awstool/internal/itemedit/models";

const props = withDefaults(
  defineProps<{
    attr: FormAttr;
    hashKey?: string;
    rangeKey?: string;
    /** false when the row is a list element (no name field) */
    showName?: boolean;
    level?: number;
  }>(),
  { showName: true, level: 0 }
);

const emit = defineEmits<{ (e: "remove"): void }>();

const typeOptions = [
  { label: "S (String)", value: "S" },
  { label: "N (Number)", value: "N" },
  { label: "B (Binary, base64)", value: "B" },
  { label: "BOOL", value: "BOOL" },
  { label: "NULL", value: "NULL" },
  { label: "L (List)", value: "L" },
  { label: "M (Map)", value: "M" },
  { label: "SS (String Set)", value: "SS" },
  { label: "NS (Number Set)", value: "NS" },
  { label: "BS (Binary Set)", value: "BS" },
];

const isKey = computed(() => {
  if (props.hashKey && props.attr.name === props.hashKey) return "HASH";
  if (props.rangeKey && props.attr.name === props.rangeKey) return "RANGE";
  return null;
});

// Smart suggestion: a List whose elements are all the same primitive type can
// be losslessly represented as a Set (SS/NS/BS). Offer a one-click conversion.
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
  props.attr.value = kids.map((c) =>
    typeof c.value === "string" ? c.value : String(c.value)
  );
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
    const b64 = result.includes(",") ? result.slice(result.indexOf(",") + 1) : result;
    props.attr.value = b64;
  };
  reader.readAsDataURL(file);
  input.value = "";
}

const b64Preview = computed(() => {
  if (props.attr.type !== "B") return null;
  const s = typeof props.attr.value === "string" ? props.attr.value : "";
  if (!s) return null;
  const bytes = Math.floor((s.length * 3) / 4);
  return bytes < 1024 ? `${bytes} B` : `${(bytes / 1024).toFixed(1)} KB`;
});

function addChild() {
  if (props.attr.type === "M") props.attr.children?.push(blankChild());
  else props.attr.children?.push(blankChild(""));
}

function removeChild(i: number) {
  props.attr.children?.splice(i, 1);
}
</script>

<template>
  <div class="attr-row" :class="{ nested: level > 0 }">
    <div class="attr-line">
      <template v-if="showName">
        <NInput
          v-model:value="attr.name"
          size="small"
          placeholder="属性名"
          class="name-input"
          :disabled="isKey !== null"
        />
        <NTag v-if="isKey" size="small" type="warning" :bordered="false">
          {{ isKey }}
        </NTag>
      </template>
      <NTag v-else size="small" :bordered="false">#</NTag>
      <NSelect
        :value="attr.type"
        size="small"
        :options="typeOptions"
        class="type-select"
        @update:value="onTypeChange"
      />
      <template v-if="attr.type === 'S' || attr.type === 'N'">
        <NInput
          v-model:value="attr.value as string"
          size="small"
          class="value-input"
          :placeholder="attr.type === 'N' ? '数字' : '文本'"
        />
      </template>
      <template v-else-if="attr.type === 'B'">
        <NInput
          v-model:value="attr.value as string"
          size="small"
          class="value-input"
          placeholder="base64"
        />
        <NButton size="tiny" @click="pickFile">选择文件</NButton>
        <span v-if="b64Preview" class="b64-info">{{ b64Preview }}</span>
        <input
          ref="fileInput"
          type="file"
          style="display: none"
          @change="onFileChosen"
        />
      </template>
      <template v-else-if="attr.type === 'BOOL'">
        <NSwitch v-model:value="attr.value as boolean" size="small" />
      </template>
      <template v-else-if="attr.type === 'NULL'">
        <span class="null-hint">无值</span>
      </template>
      <template v-else-if="attr.type === 'SS' || attr.type === 'NS' || attr.type === 'BS'">
        <NDynamicTags
          :value="(attr.value as string[]) ?? []"
          size="small"
          class="value-input"
          @update:value="(v: string[]) => (attr.value = v)"
        />
      </template>
      <template v-else-if="attr.type === 'L' || attr.type === 'M'">
        <span class="null-hint">{{ attr.type === "L" ? "列表元素 ↓" : "Map 属性 ↓" }}</span>
        <NTag
          v-if="setSuggestion"
          size="small"
          type="info"
          :bordered="false"
          class="suggestion"
          @click="convertToSet"
        >
          建议转 {{ setSuggestion }} ⟶
        </NTag>
        <NButton size="tiny" @click="addChild">
          + {{ attr.type === "L" ? "元素" : "属性" }}
        </NButton>
      </template>
      <NButton
        v-if="level > 0 || showName"
        size="tiny"
        type="error"
        quaternary
        :disabled="isKey !== null"
        :title="isKey ? '主键属性不可删除' : undefined"
        @click="emit('remove')"
      >
        删除
      </NButton>
    </div>
    <div v-if="(attr.type === 'L' || attr.type === 'M') && attr.children" class="children">
      <FormAttrRow
        v-for="(child, i) in attr.children"
        :key="i"
        :attr="child"
        :hash-key="attr.type === 'M' ? hashKey : ''"
        :range-key="attr.type === 'M' ? rangeKey : ''"
        :show-name="attr.type === 'M'"
        :level="level + 1"
        @remove="removeChild(i)"
      />
      <div v-if="attr.children.length === 0" class="empty-hint">空 {{ attr.type }}</div>
    </div>
  </div>
</template>

<style scoped>
.attr-row {
  margin-bottom: 6px;
}
.attr-line {
  display: flex;
  align-items: center;
  gap: 6px;
}
.nested {
  border-left: 2px solid rgba(128, 128, 128, 0.35);
  padding-left: 8px;
}
.name-input {
  width: 160px;
}
.type-select {
  width: 140px;
}
.value-input {
  flex: 1;
}
.null-hint {
  flex: 1;
  color: var(--muted);
  font-size: 12px;
}
.suggestion {
  cursor: pointer;
}
.b64-info {
  color: var(--faint);
  font-size: 11px;
  white-space: nowrap;
}
.children {
  margin: 4px 0 4px 12px;
}
.empty-hint {
  color: var(--faint);
  font-size: 12px;
  padding: 2px 0;
}
</style>
