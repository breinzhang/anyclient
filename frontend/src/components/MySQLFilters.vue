<script setup lang="ts">
import { computed, ref, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppInput from "./ui/AppInput.vue";
import AppModal from "./ui/AppModal.vue";
import AppSelect from "./ui/AppSelect.vue";
import MySQLFilterGroup from "./MySQLFilterGroup.vue";
import { blankCondition, copyQuery, emptyQuery, removeConditions, request, summaries, validate, type Field, type Query } from "../lib/mysqlQuery";
import { confirm, toast } from "../lib/feedback";
import { errMsg } from "../lib/state";
import { copyText } from "../lib/clipboard";
import { PreviewTableSQL } from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/service";

const props = defineProps<{
  connection: string; database: string; table: string; fields: Field[];
  applied: Query; page: number; pageSize: number; loading: boolean;
}>();
const emit = defineEmits<{ apply: [q: Query]; edit: [sql: string] }>();
const draft = defineModel<Query>({ required: true });
const panel = ref<"filter" | "sort" | "">("");
const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(props.applied));
const chips = computed(() => summaries(props.applied.filter));
const storageKey = computed(() => "anyclient.mysql.filters." + JSON.stringify([props.connection, props.database, props.table]));
const saved = ref<{ name: string; query: Query }[]>([]);
const name = ref("");
const saving = ref(false);
const preview = ref("");
const previewing = ref(false);
const selectedPreset = ref<string | null>(null);
const activePreset = computed(() => saved.value.find(s =>
  s.name === selectedPreset.value && JSON.stringify(s.query) === JSON.stringify(draft.value)
)?.name ?? null);
const directions = [{ label: "升序 ASC", value: "ASC" }, { label: "降序 DESC", value: "DESC" }];

watch(storageKey, key => {
  panel.value = "";
  saved.value = [];
  selectedPreset.value = null;
  try {
    const list = JSON.parse(localStorage.getItem(key) ?? "[]");
    if (Array.isArray(list)) saved.value = list.filter(s => typeof s?.name === "string" && s.query);
  } catch {
    toast("读取已保存的筛选失败", "error");
  }
}, { immediate: true });

function valid(q: Query) {
  try {
    validate(q, props.fields);
    return true;
  } catch (e) {
    toast(errMsg(e), "error");
    return false;
  }
}

function apply(q: Query) {
  if (!valid(q)) return;
  draft.value = copyQuery(q);
  emit("apply", copyQuery(q));
}

function restore(key: string) {
  const item = saved.value.find(s => s.name === key);
  if (!item || !valid(item.query)) return;
  selectedPreset.value = key;
  apply(item.query);
}

function removeChip(index: number) {
  const q = copyQuery(props.applied);
  let i = 0;
  removeConditions(q.filter, () => i++ === index);
  apply(q);
}

function addSort() {
  const next = props.fields.find(f => !draft.value.sorts.some(s => s.column === f.name));
  if (next) draft.value.sorts.push({ column: next.name, direction: "ASC" });
}

function move(i: number, by: number) {
  const sorts = draft.value.sorts;
  sorts.splice(i + by, 0, ...sorts.splice(i, 1));
}

function toggle(target: "filter" | "sort") {
  const children = draft.value.filter.children;
  if (panel.value === "filter" && children.length === 1 && "column" in children[0] && !children[0].column) {
    children.pop();
  }
  panel.value = panel.value === target ? "" : target;
  if (panel.value === "filter" && !draft.value.filter.children.length) draft.value.filter.children.push(blankCondition());

}

async function showSQL(edit: boolean) {
  if (!valid(draft.value)) return;
  const key = storageKey.value;
  previewing.value = true;
  try {
    const sql = await PreviewTableSQL(props.connection, props.database, props.table,
      request(draft.value, dirty.value ? 1 : props.page, props.pageSize));
    if (key !== storageKey.value) return;
    if (edit) emit("edit", sql);
    else preview.value = sql;
  } catch (e) {
    toast(errMsg(e), "error");
  } finally {
    previewing.value = false;
  }
}

function persist(list: typeof saved.value) {
  try {
    localStorage.setItem(storageKey.value, JSON.stringify(list));
    saved.value = list;
    saving.value = false;
  } catch {
    toast("无法写入本地存储", "error");
  }
}

async function save() {
  const key = name.value.trim();
  if (!key || !valid(draft.value)) return;
  const rest = saved.value.filter(s => s.name !== key);
  if (rest.length !== saved.value.length && !await confirm({ title: `覆盖筛选「${key}」？`, confirmText: "覆盖" })) return;
  persist([{ name: key, query: copyQuery(draft.value) }, ...rest]);
  selectedPreset.value = key;
}

async function forget(key: string) {
  if (await confirm({ title: `删除筛选「${key}」？`, confirmText: "删除", destructive: true })) {
    persist(saved.value.filter(s => s.name !== key));
  }
}
</script>

<template>
  <section class="query" aria-label="表查询条件">
    <div class="toolbar">
      <AppButton size="sm" icon="filter" :aria-expanded="panel === 'filter'" @click="toggle('filter')">筛选{{ chips.length ? ' ' + chips.length : '' }}</AppButton>
      <AppButton size="sm" :aria-expanded="panel === 'sort'" @click="toggle('sort')">排序{{ applied.sorts.length ? ' ' + applied.sorts.length : '' }}</AppButton>
      <AppSelect v-if="saved.length" class="presets" size="sm" label="已保存的筛选" placeholder="已保存的筛选" :model-value="activePreset"
        :options="saved.map(s => ({ label: s.name, value: s.name }))"
        @update:model-value="restore" />
      <AppButton size="sm" variant="ghost" @click="name = activePreset ?? ''; saving = true">保存筛选</AppButton>
      <AppButton size="sm" variant="ghost" :disabled="previewing" @click="showSQL(false)">查看 SQL</AppButton>
      <AppButton size="sm" variant="ghost" icon="terminal" :disabled="previewing" @click="showSQL(true)">在 SQL 编辑器打开</AppButton>
      <span class="spacer" />
      <span v-if="dirty" class="pending">未应用</span>
      <AppButton v-if="dirty" size="sm" variant="ghost" @click="draft = copyQuery(applied); panel = ''">撤销编辑</AppButton>
      <AppButton v-if="dirty || chips.length || applied.sorts.length" variant="ghost" size="sm" @click="panel = ''; apply(emptyQuery())">重置</AppButton>
      <AppButton size="sm" variant="primary" :loading="loading" @click="apply(draft)">查询</AppButton>
    </div>
    <form v-if="panel" class="editor" @submit.prevent="apply(draft)">
      <MySQLFilterGroup v-if="panel === 'filter'" :group="draft.filter" :fields="fields" :depth="0" />
      <template v-else>
        <div v-for="(sort, i) in draft.sorts" :key="i" class="sort-row">
          <span class="mono">{{ i + 1 }}</span>
          <AppSelect v-model="sort.column" label="排序列" size="sm" class="sort-field"
            :options="fields.filter(f => !draft.sorts.some(s => s !== sort && s.column === f.name)).map(f => ({ label: f.name, value: f.name }))" />
          <AppSelect v-model="sort.direction" label="排序方向" size="sm" class="direction" :options="directions" />
          <AppIconButton icon="chevronUp" size="sm" label="提高优先级" :disabled="!i" @click="move(i, -1)" />
          <AppIconButton icon="chevronDown" size="sm" label="降低优先级" :disabled="i === draft.sorts.length - 1" @click="move(i, 1)" />
          <AppIconButton icon="x" size="sm" label="移除排序" @click="draft.sorts.splice(i, 1)" />
        </div>
        <AppButton size="sm" variant="ghost" icon="plus" :disabled="draft.sorts.length >= fields.length" @click="addSort">添加排序</AppButton>
      </template>
      <button type="submit" hidden>应用条件</button>
    </form>
    <div v-if="(chips.length || applied.sorts.length) && !panel" class="chips">
      <template v-for="(chip, i) in chips" :key="i">
        <span v-if="chip.prefix">{{ chip.prefix }}</span>
        <button class="chip" :title="chip.label" :disabled="loading || dirty" @click="removeChip(i)"><span>{{ chip.label }}</span> ×</button>
        <span v-if="chip.suffix">{{ chip.suffix }}</span>
      </template>
      <button v-for="(s,i) in applied.sorts" :key="s.column" class="chip sort" :disabled="loading || dirty"
        @click="apply({ ...applied, sorts: applied.sorts.filter((_,j) => j !== i) })">{{ i + 1 }}. {{ s.column }} {{ s.direction }} ×</button>
    </div>
    <AppModal :open="!!preview" title="SQL 预览" :width="720" @update:open="preview = ''">
      <pre class="mono">{{ preview }}</pre>
      <template #footer>
        <AppButton @click="copyText(preview, 'SQL')">复制 SQL</AppButton>
        <AppButton variant="primary" @click="emit('edit', preview); preview = ''">在 SQL 编辑器打开</AppButton>
      </template>
    </AppModal>
    <AppModal v-model:open="saving" title="保存筛选" :subtitle="database + ' / ' + table">
      <AppInput v-model="name" placeholder="筛选名称" autofocus @enter="save" />
      <p class="notice">条件值和排序保存在本机，仅对当前连接和表生效。</p>
      <div v-for="s in saved" :key="s.name" class="sort-row">
        <span class="spacer">{{ s.name }}</span>
        <AppIconButton icon="trash" :label="'删除 ' + s.name" @click="forget(s.name)" />
      </div>
      <template #footer>
        <AppButton @click="saving = false">取消</AppButton>
        <AppButton variant="primary" :disabled="!name.trim()" @click="save">保存</AppButton>
      </template>
    </AppModal>
  </section>
</template>

<style scoped>
.query { display: flex; flex-direction: column; gap: var(--s2); flex: none; margin-bottom: var(--s3); max-height: 46%; }
.toolbar, .sort-row, .chips { display: flex; align-items: center; gap: var(--s2); flex-wrap: wrap; }
.spacer { flex: 1; }
.pending, .notice, .chips, .sort-row { color: var(--text-2); font-size: var(--fs-xs); }
.presets { width: 148px; }
.editor { padding: var(--s3); border: 1px solid var(--border-subtle); border-radius: var(--r-md); background: var(--bg-subtle); overflow: auto; }
.sort-row { margin-bottom: var(--s2); }
.sort-field { width: min(42%, 320px); }
.direction { width: 142px; }
.chips { overflow: auto; gap: 5px; }
.chip { display: inline-flex; align-items: center; gap: 7px; padding: 4px 8px; background: var(--accent-soft); color: var(--accent); border-radius: var(--r-sm); }
.chip span { max-width: 240px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.chip.sort { background: var(--bg-fill); color: var(--text-2); }
.chip:hover { box-shadow: inset 0 0 0 1px currentColor; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--fs-sm); }
.notice { margin-block: var(--s3); }
</style>
