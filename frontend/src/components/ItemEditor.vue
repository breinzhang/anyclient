<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import {
  NAlert,
  NButton,
  NSpin,
  NTabPane,
  NTabs,
  NTag,
  useDialog,
  useMessage,
} from "naive-ui";
import type { FormAttr } from "../../bindings/github.com/brein/awstool/internal/itemedit/models";
import * as ItemEditor from "../../bindings/github.com/brein/awstool/internal/itemedit/service";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import type { TableInfo } from "../../bindings/github.com/brein/awstool/internal/ddb/models";
import CodeJsonEditor from "./CodeJsonEditor.vue";
import FormAttrRow from "./FormAttrRow.vue";
import { errMsg } from "../lib/state";

export type DynamoItem = Record<string, any>;

const props = withDefaults(
  defineProps<{
    connName: string;
    table: string;
    tableInfo: TableInfo | null;
    item: DynamoItem | null;
    mode?: "create" | "edit" | "view";
  }>(),
  { mode: "create" }
);

const emit = defineEmits<{
  (e: "saved", item: DynamoItem): void;
  (e: "cancel"): void;
}>();

const message = useMessage();
const dialog = useDialog();

const mode = computed(() => props.mode);
const hashKey = computed(() => props.tableInfo?.hashKey.name ?? "");
const rangeKey = computed(() => props.tableInfo?.rangeKey?.name ?? "");

type EditorTab = "json" | "dynamo" | "form";
const activeTab = ref<EditorTab>(props.mode === "create" ? "form" : "dynamo");
const canonical = ref<DynamoItem>(
  props.item ? JSON.parse(JSON.stringify(props.item)) : {}
);
const jsonText = ref("");
const dynamoText = ref(JSON.stringify(canonical.value, null, 2));
const formAttrs = ref<FormAttr[]>([]);
const busy = ref(false);
const lastError = ref("");

// Track the original key so we can offer to delete the old row when the key
// changed during an edit.
const originalKey = computed<DynamoItem>(() => {
  const out: DynamoItem = {};
  for (const k of [hashKey.value, rangeKey.value]) {
    if (k && props.item && props.item[k] !== undefined) out[k] = props.item[k];
  }
  return out;
});

const keyChanged = computed(() => {
  if (mode.value !== "edit") return false;
  return JSON.stringify(originalKey.value) !== JSON.stringify(currentKey());
});

// dirty tracks whether the CURRENT tab content was edited since the last
// canonical render. Tab switches only re-canonicalise when dirty, so switching
// between modes never applies the lossy plain-JSON projection to untouched
// data (B/BS/SS/NS types survive plain round trips).
const dirty = ref(false);
const rendering = ref(false);

function markDirty(): void {
  if (!rendering.value) dirty.value = true;
}

function currentKey(): DynamoItem {
  const out: DynamoItem = {};
  for (const k of [hashKey.value, rangeKey.value]) {
    if (k && canonical.value[k] !== undefined) out[k] = canonical.value[k];
  }
  return out;
}

function renderTab(tab: EditorTab): void {
  rendering.value = true;
  // CM emits + form deep-watch fire during the watcher flush, so only clear
  // the rendering guard (and dirty) after nextTick.
  const done = () => {
    void nextTick(() => {
      rendering.value = false;
      dirty.value = false;
    });
  };
  if (tab === "json") {
    ItemEditor.ToPlainText(canonical.value)
      .then((t) => {
        jsonText.value = t ?? "";
        lastError.value = "";
        done();
      })
      .catch((e) => {
        lastError.value = errMsg(e);
        done();
      });
  } else if (tab === "dynamo") {
    dynamoText.value = JSON.stringify(canonical.value, null, 2);
    lastError.value = "";
    done();
  } else {
    ItemEditor.ToForm(canonical.value)
      .then((f) => {
        formAttrs.value = f ?? [];
        lastError.value = "";
        done();
      })
      .catch((e) => {
        lastError.value = errMsg(e);
        done();
      });
  }
}

async function canonicalizeCurrent(): Promise<boolean> {
  try {
    if (activeTab.value === "json") {
      const c = await ItemEditor.FromPlainText(
        jsonText.value === "" ? "{}" : jsonText.value
      );
      canonical.value = c ?? {};
    } else if (activeTab.value === "dynamo") {
      const c = await ItemEditor.ParseDynamo(dynamoText.value);
      canonical.value = c ?? {};
    } else {
      const c = await ItemEditor.FromForm(formAttrs.value);
      canonical.value = c ?? {};
    }
    lastError.value = "";
    return true;
  } catch (e) {
    lastError.value = errMsg(e);
    return false;
  }
}

function switchTab(tab: EditorTab) {
  if (tab === activeTab.value) return;
  busy.value = true;
  const proceed = () => {
    activeTab.value = tab;
    renderTab(tab);
  };
  if (dirty.value) {
    canonicalizeCurrent()
      .then((ok) => {
        if (ok) proceed(); // otherwise keep user on the failing tab
      })
      .finally(() => (busy.value = false));
  } else {
    proceed();
    busy.value = false;
  }
}

async function save(): Promise<void> {
  busy.value = true;
  try {
    if (dirty.value && !(await canonicalizeCurrent())) return;
    await ItemEditor.Validate(canonical.value, hashKey.value, rangeKey.value);
    await DDB.PutItem(props.connName, props.table, canonical.value);
    if (keyChanged.value) {
      dialog?.warning({
        title: "主键已修改",
        content: "原条目的主键值与保存后的不同。是否删除旧条目？",
        positiveText: "删除旧条目",
        negativeText: "保留",
        onPositiveClick: async () => {
          await DDB.DeleteItem(
            props.connName,
            props.table,
            originalKey.value
          );
        },
      });
    }
    message.success("保存成功");
    emit("saved", canonical.value);
  } catch (e) {
    lastError.value = errMsg(e);
  } finally {
    busy.value = false;
  }
}

// For create mode: start with an item that already contains the key attrs.
watch(
  () => props.item,
  (it) => {
    canonical.value = it ? JSON.parse(JSON.stringify(it)) : {};
    if (mode.value === "create" && hashKey.value) {
      canonical.value[hashKey.value] =
        canonical.value[hashKey.value] ??
        ({ [attrTypeDefault(hashKey.value)]: "" } as DynamoItem);
    }
    activeTab.value = mode.value === "create" ? "form" : "dynamo";
    renderTab(activeTab.value);
  },
  { immediate: true }
);

// Form rows are mutated in place by FormAttrRow; a deep watch marks dirty.
watch(formAttrs, () => markDirty(), { deep: true });

function attrTypeDefault(keyName: string): string {
  if (keyName === hashKey.value) return props.tableInfo?.hashKey.type ?? "S";
  if (keyName === rangeKey.value) return props.tableInfo?.rangeKey?.type ?? "S";
  return "S";
}

function addAttr() {
  let name = "attr";
  let i = 1;
  const names = new Set(formAttrs.value.map((a) => a.name));
  while (names.has(name)) name = `attr${++i}`;
  formAttrs.value.push({ name, type: "S", value: "" });
}

const canSave = computed(() => mode.value !== "view");
const saveLabel = computed(() =>
  mode.value === "create" ? "创建条目" : "保存条目"
);
</script>

<template>
  <div class="editor">
    <div class="head">
      <NTag size="small" :type="mode === 'view' ? 'info' : 'success'">
        {{ mode === "view" ? "查看" : mode === "edit" ? "编辑" : "新建" }}
      </NTag>
      <span class="table-name">{{ table }}</span>
      <NTag v-if="hashKey" size="small" type="warning" :bordered="false">
        分区键: {{ hashKey }}
        <template v-if="rangeKey"> / 排序键: {{ rangeKey }}</template>
      </NTag>
      <div class="spacer" />
      <NButton
        v-if="canSave"
        size="small"
        type="primary"
        :loading="busy"
        @click="save"
      >
        {{ saveLabel }}
      </NButton>
      <NButton size="small" quaternary @click="emit('cancel')">关闭</NButton>
    </div>

    <NTabs
      :value="activeTab"
      type="segment"
      size="small"
      class="tabs"
      @update:value="(v: string) => switchTab(v as EditorTab)"
    >
      <NTabPane name="json" tab="JSON 模式">
        <CodeJsonEditor
          v-model="jsonText"
          lang="json"
          :readonly="mode === 'view'"
          @update:model-value="markDirty"
        />
        <div class="hint">普通 JSON。保存时按类型推导：string→S、数字→N、bool→BOOL、数组→L、对象→M。</div>
      </NTabPane>
      <NTabPane name="dynamo" tab="DynamoDB JSON">
        <CodeJsonEditor
          v-model="dynamoText"
          lang="dynamo"
          :readonly="mode === 'view'"
          @update:model-value="markDirty"
        />
        <div class="hint">
          原生 DynamoDB JSON，N 值必须为字符串，如
          <code>{"age": {"N": "35"}}</code>
        </div>
      </NTabPane>
      <NTabPane name="form" tab="Form 图形编辑">
        <div class="form-area">
          <FormAttrRow
            v-for="(attr, i) in formAttrs"
            :key="i"
            :attr="attr"
            :hash-key="hashKey"
            :range-key="rangeKey"
            show-name
            @remove="formAttrs.splice(i, 1)"
          />
          <NButton v-if="mode !== 'view'" size="small" dashed class="add-attr" @click="addAttr">
            + 新增属性
          </NButton>
        </div>
      </NTabPane>
    </NTabs>

    <NAlert v-if="lastError" type="error" class="error" :bordered="false">
      {{ lastError }}
    </NAlert>
    <div v-if="keyChanged" class="hint warn">主键已修改：保存后旧条目将保留，可选择删除。</div>
    <NSpin v-if="busy" size="small" class="spin" />
  </div>
</template>

<style scoped>
.editor {
  position: relative;
}
.head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.spacer {
  flex: 1;
}
.table-name {
  font-weight: 600;
}
.tabs {
  margin-top: 4px;
}
.hint {
  color: var(--muted);
  font-size: 12px;
  margin-top: 6px;
}
.hint.warn {
  color: #e6a23c;
}
.hint code {
  background: rgba(128, 128, 128, 0.15);
  padding: 0 4px;
  border-radius: 3px;
}
.form-area {
  padding: 10px 4px;
  min-height: 240px;
  max-height: 480px;
  overflow: auto;
}
.add-attr {
  margin-top: 8px;
  width: 100%;
}
.error {
  margin-top: 8px;
  white-space: pre-wrap;
}
.spin {
  position: absolute;
  right: 12px;
  bottom: 12px;
}
</style>
