<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import AppModal from "./ui/AppModal.vue";
import AppButton from "./ui/AppButton.vue";
import AppSegmented from "./ui/AppSegmented.vue";
import AppIcon from "./ui/AppIcon.vue";
import CodeJsonEditor from "./CodeJsonEditor.vue";
import FormAttrRow from "./FormAttrRow.vue";
import { copyText } from "../lib/clipboard";
import { toast, confirm } from "../lib/feedback";
import { attrDisplay } from "../lib/ddbfmt";
import { errMsg } from "../lib/state";
import type { FormAttr } from "../../bindings/github.com/brein/awstool/internal/itemedit/models";
import * as ItemEditor from "../../bindings/github.com/brein/awstool/internal/itemedit/service";
import * as DDB from "../../bindings/github.com/brein/awstool/internal/ddb/service";
import type { TableInfo } from "../../bindings/github.com/brein/awstool/internal/ddb/models";

export type DynamoItem = Record<string, any>;

// Item editor dialog. One canonical DynamoDB-JSON item sits behind three
// views of it (form, plain JSON, DynamoDB JSON); a view is re-rendered from
// the canonical item only when the user actually changed it, so switching
// views never round-trips untouched data through the lossy plain-JSON form.
const props = withDefaults(
  defineProps<{
    open: boolean;
    connName: string;
    table: string;
    tableInfo: TableInfo | null;
    item: DynamoItem | null;
    mode?: "create" | "edit";
  }>(),
  { mode: "create" }
);

const emit = defineEmits<{
  (e: "update:open", v: boolean): void;
  (e: "saved", item: DynamoItem): void;
}>();

type EditorTab = "form" | "json" | "dynamo";
const TABS = [
  { label: "表单", value: "form" },
  { label: "JSON", value: "json" },
  { label: "DynamoDB JSON", value: "dynamo" },
];

const mode = computed(() => props.mode);
const hashKey = computed(() => props.tableInfo?.hashKey.name ?? "");
const rangeKey = computed(() => props.tableInfo?.rangeKey?.name ?? "");

const activeTab = ref<EditorTab>("form");
const canonical = ref<DynamoItem>({});
const jsonText = ref("");
const dynamoText = ref("");
const formAttrs = ref<FormAttr[]>([]);
const busy = ref(false);
const lastError = ref("");
const originalKey = ref<DynamoItem>({});

// dirty tracks whether the CURRENT view was edited since it was rendered.
// hasChanges tracks whether any edit occurred since the modal opened.
const dirty = ref(false);
const hasChanges = ref(false);
const rendering = ref(false);

function markDirty(): void {
  if (!rendering.value) {
    dirty.value = true;
    hasChanges.value = true;
  }
}

async function copyCurrent(): Promise<void> {
  try {
    if (activeTab.value === "dynamo") {
      await copyText(dynamoText.value, "DynamoDB JSON");
      return;
    }
    if (activeTab.value === "json") {
      await copyText(jsonText.value, "JSON");
      return;
    }
    const item = (await ItemEditor.FromForm(formAttrs.value)) ?? canonical.value;
    const plain = await ItemEditor.ToPlainText(item);
    await copyText(plain ?? "{}", "JSON");
  } catch (e) {
    lastError.value = errMsg(e);
  }
}

function currentKey(): DynamoItem {
  const out: DynamoItem = {};
  for (const k of [hashKey.value, rangeKey.value]) {
    if (k && canonical.value[k] !== undefined) out[k] = canonical.value[k];
  }
  return out;
}

const keyChanged = computed(
  () => mode.value === "edit" && JSON.stringify(originalKey.value) !== JSON.stringify(currentKey())
);

const title = computed(() => {
  if (mode.value === "create") return `新建条目 · ${props.table}`;
  const parts = Object.entries(currentKey()).map(([k, v]) => `${k} = ${attrDisplay(v, 40)}`);
  return parts.join(" · ") || props.table;
});

function attrTypeDefault(keyName: string): string {
  if (keyName === hashKey.value) return props.tableInfo?.hashKey.type ?? "S";
  if (keyName === rangeKey.value) return props.tableInfo?.rangeKey?.type ?? "S";
  return "S";
}

function renderTab(tab: EditorTab): void {
  rendering.value = true;
  // The editors emit during the watcher flush, so the guard only clears on
  // the next tick.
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
      canonical.value = (await ItemEditor.FromPlainText(jsonText.value === "" ? "{}" : jsonText.value)) ?? {};
    } else if (activeTab.value === "dynamo") {
      canonical.value = (await ItemEditor.ParseDynamo(dynamoText.value)) ?? {};
    } else {
      canonical.value = (await ItemEditor.FromForm(formAttrs.value)) ?? {};
    }
    lastError.value = "";
    return true;
  } catch (e) {
    lastError.value = errMsg(e);
    return false;
  }
}

function switchTab(tab: EditorTab) {
  if (tab === activeTab.value || busy.value) return;
  if (!dirty.value) {
    activeTab.value = tab;
    renderTab(tab);
    return;
  }
  busy.value = true;
  canonicalizeCurrent()
    .then((ok) => {
      // On a parse error the user stays on the view that needs fixing.
      if (!ok) return;
      activeTab.value = tab;
      renderTab(tab);
    })
    .finally(() => (busy.value = false));
}

function addAttr() {
  let name = "attr";
  let i = 1;
  const names = new Set(formAttrs.value.map((a) => a.name));
  while (names.has(name)) name = `attr${++i}`;
  formAttrs.value.push({ name, type: "S", value: "" });
}

async function save(): Promise<void> {
  busy.value = true;
  try {
    if (dirty.value && !(await canonicalizeCurrent())) return;
    await ItemEditor.Validate(canonical.value, hashKey.value, rangeKey.value);
    await DDB.PutItem(props.connName, props.table, canonical.value);
    const saved = JSON.parse(JSON.stringify(canonical.value)) as DynamoItem;
    if (keyChanged.value) {
      const drop = await confirm({
        title: "主键已修改",
        message: `原条目（${Object.entries(originalKey.value)
          .map(([k, v]) => `${k} = ${attrDisplay(v, 40)}`)
          .join(" · ")}）仍然保留。删除它？`,
        confirmText: "删除原条目",
        cancelText: "保留",
      });
      if (drop) {
        try {
          await DDB.DeleteItem(props.connName, props.table, originalKey.value);
        } catch (e) {
          toast(`原条目删除失败：${errMsg(e)}`, "error");
        }
      }
    }
    toast(mode.value === "create" ? "已创建" : "已保存");
    emit("saved", saved);
  } catch (e) {
    lastError.value = errMsg(e);
  } finally {
    busy.value = false;
  }
}

// Every open starts from the item as it is on the server.
watch(
  () => props.open,
  (v) => {
    if (!v) return;
    canonical.value = props.item ? (JSON.parse(JSON.stringify(props.item)) as DynamoItem) : {};
    originalKey.value = {};
    for (const k of [hashKey.value, rangeKey.value]) {
      if (k && canonical.value[k] !== undefined) originalKey.value[k] = canonical.value[k];
    }
    if (mode.value === "create" && hashKey.value) {
      canonical.value[hashKey.value] =
        canonical.value[hashKey.value] ?? ({ [attrTypeDefault(hashKey.value)]: "" } as DynamoItem);
    }
    activeTab.value = mode.value === "create" ? "form" : "dynamo";
    lastError.value = "";
    busy.value = false;
    hasChanges.value = false;
    renderTab(activeTab.value);
  }
);

// Form rows are mutated in place by FormAttrRow; a deep watch marks dirty.
watch(formAttrs, () => markDirty(), { deep: true });
</script>

<template>
  <AppModal
    :open="open"
    :title="title"
    :width="960"
    :close-on-overlay="!busy"
    :close-on-esc="!busy"
    @update:open="emit('update:open', $event)"
  >
    <template #header>
      <h2 class="t-title editor__title">{{ title }}</h2>
      <span v-if="mode === 'edit' && hasChanges" class="editor__dirty-dot" title="已修改" />
    </template>

    <div v-if="open" class="editor reveal-host">
      <div class="editor__bar">
        <AppSegmented
          :model-value="activeTab"
          :options="TABS"
          label="编辑方式"
          @update:model-value="(v: string) => switchTab(v as EditorTab)"
        />
        <AppButton variant="ghost" size="sm" icon="copy" class="editor__copy reveal" @click="copyCurrent">
          复制
        </AppButton>
      </div>
      <div class="editor__pane">
        <CodeJsonEditor
          v-if="activeTab === 'json'"
          v-model="jsonText"
          lang="json"
          @update:model-value="markDirty"
        />
        <CodeJsonEditor
          v-else-if="activeTab === 'dynamo'"
          v-model="dynamoText"
          lang="dynamo"
          @update:model-value="markDirty"
        />
        <div v-else class="editor__form">
          <FormAttrRow
            v-for="(attr, i) in formAttrs"
            :key="i"
            :attr="attr"
            :hash-key="hashKey"
            :range-key="rangeKey"
            @remove="formAttrs.splice(i, 1)"
          />
          <AppButton variant="ghost" icon="plus" class="editor__add" @click="addAttr">
            新增属性
          </AppButton>
        </div>
      </div>
    </div>

    <template #footer>
      <p v-if="lastError" class="error-line"><AppIcon name="alert" />{{ lastError }}</p>
      <AppButton @click="emit('update:open', false)">取消</AppButton>
      <AppButton variant="primary" :loading="busy" @click="save">
        {{ mode === "create" ? "创建" : "保存" }}
      </AppButton>
    </template>
  </AppModal>
</template>

<style scoped>
.editor {
  display: flex;
  flex-direction: column;
  gap: var(--s4);
}

.editor__bar {
  display: flex;
  align-items: center;
  gap: var(--s3);
  flex: none;
}

.editor__title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.editor__dirty-dot {
  width: var(--s2);
  height: var(--s2);
  border-radius: 50%;
  flex: none;
  background: var(--accent);
}

.editor__copy {
  margin-left: auto;
}

/* Grow with the window, but never past what leaves room for the dialog chrome. */
.editor__pane {
  /* 24px of padding plus whole 24px lines (18 lines at the default window height). */
  height: clamp(264px, calc(100vh - 336px), 504px);
  background: var(--bg-canvas);
  border-radius: var(--r-lg);
  overflow: hidden;
}

.editor__form {
  height: 100%;
  overflow-y: auto;
  padding: var(--s4) var(--s6);
  display: flex;
  flex-direction: column;
  gap: var(--s2);
}

.editor__add {
  align-self: flex-start;
  margin-top: var(--s2);
}
</style>
