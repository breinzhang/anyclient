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
    /** false when the row is a list element (no name field) */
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

// Key attributes are part of the item's identity: locked, and marked with the
// accent dot rather than a HASH / RANGE badge.
const isKey = computed(() => {
  if (props.hashKey && props.attr.name === props.hashKey) return "hash";
  if (props.rangeKey && props.attr.name === props.rangeKey) return "range";
  return null;
});

// A List whose elements all share one primitive type converts losslessly to a
// Set (SS/NS/BS); offer that as a one-click action while it applies.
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

function addChild() {
  props.attr.children?.push(blankChild());
}

function removeChild(i: number) {
  props.attr.children?.splice(i, 1);
}
</script>

<template>
  <div class="attr" :class="{ 'is-nested': level > 0 }">
    <div class="attr__line reveal-host">
      <span v-if="isKey" class="attr__key" :title="isKey === 'hash' ? '分区键' : '排序键'" />
      <AppInput
        v-if="showName"
        v-model="attr.name"
        bare
        mono
        class="attr__name"
        placeholder="属性名"
        :disabled="isKey !== null || readonly"
        :aria-label="isKey === 'hash' ? '分区键' : isKey === 'range' ? '排序键' : '属性名'"
      />
      <AppSelect
        :model-value="attr.type"
        :options="typeOptions"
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
        class="grow"
        :mono="attr.type === 'N'"
        :placeholder="attr.type === 'N' ? '0' : '文本'"
        :disabled="readonly"
        aria-label="属性值"
      />
      <template v-else-if="attr.type === 'B'">
        <AppInput v-model="attr.value as string" bare mono class="grow" placeholder="base64" :disabled="readonly" aria-label="属性值" />
        <span v-if="b64Size" class="attr__size t-2">{{ b64Size }}</span>
        <AppButton v-if="!readonly" size="sm" @click="pickFile">选择文件</AppButton>
        <input ref="fileInput" type="file" hidden @change="onFileChosen" />
      </template>
      <AppSwitch v-else-if="attr.type === 'BOOL'" v-model="attr.value as boolean" label="布尔值" :disabled="readonly" />
      <span v-else-if="attr.type === 'NULL'" class="attr__null t-2 mono">NULL</span>
      <AppTagInput
        v-else-if="isSet"
        v-model="attr.value as string[]"
        bare
        class="grow"
        :placeholder="attr.type === 'SS' ? '输入后回车' : '0'"
        mono
        label="集合成员"
        :disabled="readonly"
      />
      <template v-else-if="isContainer">
        <AppButton v-if="setSuggestion && !readonly" size="sm" variant="ghost" @click="convertToSet">
          转为 {{ setSuggestion }}
        </AppButton>
        <AppButton v-if="!readonly" size="sm" variant="ghost" icon="plus" @click="addChild">
          {{ isList ? "元素" : "属性" }}
        </AppButton>
      </template>

      <!-- Key attributes are part of the item's identity and cannot be removed. -->
      <AppIconButton
        v-if="(level > 0 || showName) && !readonly && isKey === null"
        icon="x"
        label="删除属性"
        size="sm"
        class="reveal"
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
        @remove="removeChild(i)"
      />
      <div v-if="attr.children.length === 0" class="attr__empty t-2 mono">[]</div>
    </div>
  </div>
</template>

<style scoped>
.attr {
  display: flex;
  flex-direction: column;
  gap: var(--s1);
}

.attr__line {
  display: flex;
  align-items: center;
  gap: var(--s2);
  min-height: var(--control-h);
}

/* Nesting is expressed by indentation alone — no rules or boxes. */
.attr__children {
  padding-left: var(--s8);
}

.attr__key {
  width: var(--s2);
  height: var(--s2);
  margin-left: var(--s3);
  border-radius: 50%;
  flex: none;
  background: var(--accent);
}

.attr__line:not(:has(.attr__key)) > .attr__name {
  margin-left: calc(var(--s3) + var(--s4));
}

.attr__name {
  width: 200px;
  flex: none;
}

.attr__type {
  width: 196px;
  flex: none;
}

.grow {
  flex: 1;
  min-width: 0;
}

.attr__size {
  white-space: nowrap;
}

.attr__null {
  padding-left: var(--s2);
}
</style>
