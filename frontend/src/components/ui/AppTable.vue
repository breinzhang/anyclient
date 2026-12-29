<script setup lang="ts" generic="T extends object">
import { computed, onBeforeUnmount, reactive, ref, useId, useSlots, watch } from "vue";
import AppCheckbox from "./AppCheckbox.vue";
import AppIcon from "./AppIcon.vue";

export interface TableColumn<T = unknown> {
  key: string;
  title: string;
  width?: string;
  minWidth?: string;
  align?: "left" | "right";
  sortable?: boolean;
  mono?: boolean;
  sticky?: boolean;
  primary?: boolean;
  sortValue?: (row: T) => string | number;
}

const props = withDefaults(
  defineProps<{
    columns: ReadonlyArray<TableColumn<T>>;
    rows: T[];
    rowKey: (row: T) => string;
    loading?: boolean;
    selectable?: boolean;
    selectableRow?: (row: T) => boolean;
    selected?: string[];
    current?: string | null;
    label?: string;
    resizeKey?: string;
    remoteSort?: { key: string; descending: boolean }[];
  }>(),
  { selected: () => [] }
);

const emit = defineEmits<{
  (e: "update:selected", keys: string[]): void;
  (e: "sort", key: string): void;
  (e: "row-click", row: T): void;
  (e: "row-open", row: T): void;
}>();

const slots = useSlots();
const captionId = useId();
const hasActions = computed(() => !!slots.actions);

// --- sorting ----------------------------------------------------------------
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
const sortKey = ref<string | null>(null);
const sortDir = ref<1 | -1>(1);
const sortAnnouncement = ref("");

const sorted = computed(() => {
  if (props.remoteSort || !sortKey.value) return props.rows;
  const col = props.columns.find((c) => c.key === sortKey.value);
  if (!col) return props.rows;
  const dir = sortDir.value;
  const raw = (row: T) =>
    col.sortValue ? col.sortValue(row) : (row as Record<string, unknown>)[col.key];
  return [...props.rows].sort((a, b) => {
    const av = raw(a);
    const bv = raw(b);
    const cmp =
      typeof av === "number" && typeof bv === "number"
        ? av - bv
        : collator.compare(String(av ?? ""), String(bv ?? ""));
    return cmp * dir;
  });
});

function toggleSort(col: TableColumn<T>) {
  if (!col.sortable) return;
  if (props.remoteSort) return emit("sort", col.key);
  if (sortKey.value !== col.key) {
    sortKey.value = col.key;
    sortDir.value = 1;
  } else if (sortDir.value === 1) {
    sortDir.value = -1;
  } else {
    sortKey.value = null;
  }
  if (sortKey.value) {
    const dirLabel = sortDir.value === 1 ? "升序" : "降序";
    sortAnnouncement.value = `按 ${col.title} ${dirLabel}排列，共 ${props.rows.length} 行`;
  } else {
    sortAnnouncement.value = `已取消按 ${col.title} 排序`;
  }
}

function direction(key: string) {
  if (props.remoteSort) {
    const rule = props.remoteSort.find(s => s.key === key);
    return rule ? (rule.descending ? "descending" : "ascending") : undefined;
  }
  return sortKey.value === key ? (sortDir.value === 1 ? "ascending" : "descending") : undefined;
}

// --- selection --------------------------------------------------------------
const canSelect = (row: T) => !props.selectableRow || props.selectableRow(row);
const rowKeys = computed(() => props.rows.filter(canSelect).map((r) => props.rowKey(r)));
const selectedSet = computed(() => new Set(props.selected));
const allChecked = computed(() => rowKeys.value.length > 0 && rowKeys.value.every((k) => selectedSet.value.has(k)));
const someChecked = computed(() => !allChecked.value && rowKeys.value.some((k) => selectedSet.value.has(k)));

function isSelected(row: T) {
  return selectedSet.value.has(props.rowKey(row));
}

function toggleRow(row: T) {
  const k = props.rowKey(row);
  const next = new Set(props.selected);
  if (next.has(k)) next.delete(k);
  else next.add(k);
  emit("update:selected", [...next]);
}

function toggleAll() {
  emit("update:selected", allChecked.value ? [] : [...rowKeys.value]);
}

// --- column resizing --------------------------------------------------------
const COL_MIN = 72;
const COL_MAX = 960;
const colWidths = reactive<Record<string, number>>({});
const resizingCol = ref<string | null>(null);

let dragStartX = 0;
let dragStartW = 0;
let dragHandleEl: HTMLElement | null = null;

function storageKey(): string | null {
  return props.resizeKey ? `anyclient.colw.${props.resizeKey}` : null;
}

function loadColWidths() {
  for (const k of Object.keys(colWidths)) delete colWidths[k];
  const sk = storageKey();
  if (!sk) return;
  try {
    const raw = localStorage.getItem(sk);
    if (!raw) return;
    const parsed = JSON.parse(raw) as Record<string, unknown>;
    for (const [k, v] of Object.entries(parsed)) {
      if (typeof v === "number" && Number.isFinite(v)) {
        colWidths[k] = Math.round(Math.max(COL_MIN, Math.min(COL_MAX, v)));
      }
    }
  } catch {
    // Ignore malformed storage entries.
  }
}

function saveColWidths() {
  const sk = storageKey();
  if (!sk) return;
  try {
    if (Object.keys(colWidths).length === 0) localStorage.removeItem(sk);
    else localStorage.setItem(sk, JSON.stringify({ ...colWidths }));
  } catch {
    // Ignore storage errors.
  }
}

watch(() => props.resizeKey, loadColWidths, { immediate: true });

function onColResizeMove(e: PointerEvent) {
  const key = resizingCol.value;
  if (!key) return;
  colWidths[key] = Math.round(Math.max(COL_MIN, Math.min(COL_MAX, dragStartW + (e.clientX - dragStartX))));
}

function stopColResize(e?: PointerEvent) {
  if (!resizingCol.value) return;
  resizingCol.value = null;
  if (e && dragHandleEl?.hasPointerCapture(e.pointerId)) {
    dragHandleEl.releasePointerCapture(e.pointerId);
  }
  dragHandleEl = null;
  window.removeEventListener("pointermove", onColResizeMove);
  window.removeEventListener("pointerup", stopColResize);
  window.removeEventListener("pointercancel", stopColResize);
  saveColWidths();
}

function onColResizeStart(e: PointerEvent, key: string) {
  if (e.button !== 0) return;
  const handle = e.currentTarget as HTMLElement | null;
  const th = handle?.closest("th");
  if (!th) return;
  resizingCol.value = key;
  dragStartX = e.clientX;
  dragStartW = th.getBoundingClientRect().width;
  dragHandleEl = handle;
  dragHandleEl?.setPointerCapture(e.pointerId);
  window.addEventListener("pointermove", onColResizeMove);
  window.addEventListener("pointerup", stopColResize);
  window.addEventListener("pointercancel", stopColResize);
}

function resetColWidth(key: string) {
  if (colWidths[key] !== undefined) {
    delete colWidths[key];
    saveColWidths();
  }
}

onBeforeUnmount(() => stopColResize());

function styleOf(col: TableColumn<T>) {
  const custom = colWidths[col.key];
  if (custom !== undefined) {
    const px = `${custom}px`;
    return {
      width: px,
      minWidth: px,
      maxWidth: px,
      textAlign: col.align ?? "left",
    };
  }
  return {
    width: col.width,
    minWidth: col.minWidth,
    textAlign: col.align ?? "left",
  };
}
</script>

<template>
  <div class="table" :class="{ 'is-selectable': selectable }">
    <div role="status" class="visually-hidden">{{ sortAnnouncement }}</div>

    <div
      tabindex="0"
      role="region"
      :aria-labelledby="captionId"
      class="table-wrap"
      :aria-busy="loading || undefined"
    >
      <table class="table__el" :class="{ 'is-pinned': selectable }">
        <caption :id="captionId" class="visually-hidden">{{ label || "数据表" }}</caption>
        <thead>
          <tr>
            <th v-if="selectable" scope="col" class="table__check">
              <span
                v-if="rowKeys.length > 0"
                class="table__check-box table__head-check"
                :class="{ 'is-visible': selected.length > 0 }"
              >
                <AppCheckbox
                  :model-value="allChecked"
                  :indeterminate="someChecked"
                  label="全选"
                  @update:model-value="toggleAll"
                />
              </span>
            </th>
            <th
              v-for="col in columns"
              :key="col.key"
              scope="col"
              class="table__th"
              :class="[
                `is-align-${col.align ?? 'left'}`,
                { 'is-sticky': col.sticky, 'is-sortable': col.sortable, 'is-primary': col.primary },
              ]"
              :style="styleOf(col)"
              :aria-sort="direction(col.key)"
            >
              <button
                v-if="col.sortable"
                type="button"
                class="table__sort-btn"
                @click="toggleSort(col)"
              >
                <span class="table__th-title">{{ col.title }}</span>
                <AppIcon
                  :name="direction(col.key) === 'descending' ? 'chevronUp' : 'chevronDown'"
                  :size="14"
                  class="table__sort"
                  :class="{ 'is-on': !!direction(col.key) }"
                />
              </button>
              <span v-else class="table__th-inner">
                <span class="table__th-title">{{ col.title }}</span>
              </span>
              <span
                class="table__col-resizer"
                :class="{ 'is-dragging': resizingCol === col.key }"
                role="separator"
                aria-orientation="vertical"
                :aria-label="`调整 ${col.title} 列宽`"
                title="拖拽调整列宽，双击重置"
                @pointerdown.stop.prevent="onColResizeStart($event, col.key)"
                @click.stop
                @dblclick.stop="resetColWidth(col.key)"
              />
            </th>
            <th v-if="hasActions" scope="col" class="table__actions">
              <span class="visually-hidden">操作</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading && rows.length === 0">
            <td :colspan="columns.length + (selectable ? 1 : 0) + (hasActions ? 1 : 0)" class="table__state">
              <div class="skeleton">
                <span v-for="i in 5" :key="i" class="skeleton__bar" :style="{ width: `${78 - i * 8}%` }" />
              </div>
            </td>
          </tr>
          <tr v-else-if="rows.length === 0">
            <td :colspan="columns.length + (selectable ? 1 : 0) + (hasActions ? 1 : 0)" class="table__state">
              <slot name="empty" />
            </td>
          </tr>
          <tr
            v-for="row in sorted"
            :key="rowKey(row)"
            class="table__row reveal-host"
            :class="{
              'is-selected': selectable && isSelected(row),
              'is-current': current != null && rowKey(row) === current,
            }"
            @click="emit('row-click', row)"
            @dblclick="emit('row-open', row)"
          >
            <td v-if="selectable" class="table__check" @click.stop>
              <span
                v-if="canSelect(row)"
                class="table__check-box row-action"
                :class="{ 'is-visible': isSelected(row) || selected.length > 0 }"
              >
                <AppCheckbox
                  :model-value="isSelected(row)"
                  label="选择此行"
                  @update:model-value="toggleRow(row)"
                />
              </span>
            </td>
            <td
              v-for="col in columns"
              :key="col.key"
              class="table__td"
              :class="[
                `is-align-${col.align ?? 'left'}`,
                { 'is-sticky': col.sticky, mono: col.mono, 'is-primary': col.primary },
              ]"
              :style="styleOf(col)"
            >
              <slot :name="`cell-${col.key}`" :row="row" :value="(row as Record<string, unknown>)[col.key]">
                <template v-if="!slots[`cell-${col.key}`]">
                  {{ (row as Record<string, unknown>)[col.key] }}
                </template>
              </slot>
            </td>
            <td v-if="hasActions" class="table__actions" @click.stop>
              <span class="row-action" :class="{ 'is-visible': current != null && rowKey(row) === current }">
                <slot name="actions" :row="row" />
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="loading" class="table__loading" aria-hidden="true" />
  </div>
</template>

<style scoped>
.table {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-lg);
  background: var(--bg);
  overflow: hidden;
}

.table-wrap {
  flex: 1;
  min-height: 0;
  overflow: auto;
  container-type: scroll-state;
}

.table-wrap:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}

.table__el {
  --check-col: 40px;
  width: max-content;
  min-width: 100%;
  border-collapse: separate;
  border-spacing: 0;
}

.table__th,
.table__td {
  text-align: left;
  vertical-align: middle;
  white-space: nowrap;
}

.table__th {
  position: sticky;
  top: 0;
  z-index: 2;
  min-block-size: 2.125rem;
  padding: 0 calc(var(--s3) + 4px) 0 var(--s3);
  background: var(--bg-subtle);
  border-block-end: 1px solid var(--border-subtle);
  font-size: var(--fs-xs);
  font-weight: 600;
  color: var(--text-2);
  overflow: visible;
}

.table__th:has(> .table__sort-btn) {
  padding: 0;
}

.table__th.is-primary {
  color: var(--text);
}

.table__sort-btn {
  display: flex;
  align-items: center;
  gap: var(--s1);
  width: 100%;
  min-block-size: 2.125rem;
  padding: 0 calc(var(--s3) + 4px) 0 var(--s3);
  text-align: inherit;
  color: inherit;
  overflow: hidden;
  transition: color var(--dur-fast) var(--ease), background-color var(--dur-fast) var(--ease);
}

.table__sort-btn:hover {
  color: var(--text);
  background: var(--bg-hover);
}

.table__sort-btn:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}

.is-align-right .table__sort-btn {
  justify-content: flex-end;
}

.table__th-inner {
  display: inline-flex;
  align-items: center;
  gap: var(--s1);
  max-width: 100%;
  overflow: hidden;
}

.table__th-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.table__col-resizer {
  position: absolute;
  inset-block: 0;
  inset-inline-end: 0;
  width: 7px;
  cursor: col-resize;
  touch-action: none;
  user-select: none;
  z-index: 2;
}

.table__col-resizer::after {
  content: "";
  position: absolute;
  inset-block: 6px;
  inset-inline-end: 1px;
  width: 1px;
  background: var(--border-subtle);
  transition:
    background-color var(--dur-fast) var(--ease),
    width var(--dur-fast) var(--ease),
    inset-block var(--dur-fast) var(--ease);
}

.table__col-resizer:hover::after,
.table__col-resizer.is-dragging::after {
  inset-block: 0;
  width: 2px;
  background: var(--accent);
}

.table__sort {
  color: var(--text-3);
  opacity: 0.45;
  flex: none;
  transition: opacity var(--dur-fast) var(--ease), color var(--dur-fast) var(--ease);
}

.table__sort-btn:hover .table__sort,
.table__sort.is-on {
  opacity: 1;
}

.table__sort.is-on {
  color: var(--accent);
}

.table__td {
  height: var(--row-h);
  padding: 0 var(--s3);
  font-size: var(--fs-sm);
  font-weight: 400;
  background: var(--bg);
  border-block-end: 1px solid var(--border-subtle);
  max-width: 280px;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: background-color var(--dur-fast) var(--ease);
}

.table__row:last-child .table__td,
.table__row:last-child .table__check,
.table__row:last-child .table__actions {
  border-block-end: 0;
}

.table__td.is-align-right {
  font-variant-numeric: tabular-nums;
}

.table__td.is-primary {
  font-weight: 500;
}

.table__td :deep(.wrap) {
  white-space: normal;
  overflow-wrap: anywhere;
}

.is-align-right {
  text-align: right;
}

.is-align-right .table__th-inner {
  justify-content: flex-end;
}

/* --- pinned columns -------------------------------------------------------- */

.table__check {
  width: var(--check-col);
  min-width: var(--check-col);
  max-width: var(--check-col);
  padding: 0 !important;
  text-align: center;
  vertical-align: middle;
  border-block-end: 1px solid var(--border-subtle);
}

th.table__check {
  height: 2.125rem;
  background: var(--bg-subtle);
}

td.table__check {
  height: var(--row-h);
  background: var(--bg);
  transition: background-color var(--dur-fast) var(--ease);
}

.table__head-check {
  opacity: 0.65;
  transition: opacity var(--dur-fast) var(--ease);
}

.table:hover .table__head-check,
.table:focus-within .table__head-check,
.table__head-check.is-visible {
  opacity: 1;
}

.table__check-box {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  vertical-align: middle;
  line-height: 0;
}

.table__actions {
  position: sticky;
  right: 0;
  z-index: 1;
  width: 1%;
  min-width: 44px;
  padding: 0 var(--s2) !important;
  text-align: right;
  vertical-align: middle;
  border-block-end: 1px solid var(--border-subtle);
}

th.table__actions {
  height: 2.125rem;
  background: var(--bg-subtle);
}

td.table__actions {
  height: var(--row-h);
  background: var(--bg);
  transition: background-color var(--dur-fast) var(--ease);
}

.table__actions .row-action {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 2px;
}

.table__check,
.table__td.is-sticky {
  position: sticky;
  left: 0;
  z-index: 1;
}

th.table__th.is-sticky {
  left: 0;
  z-index: 3;
}

.table__td.is-sticky,
th.table__th.is-sticky {
  box-shadow: 1px 0 0 var(--border-subtle);
}

th.table__check,
th.table__actions {
  top: 0;
  z-index: 4;
}

.table__el.is-pinned .table__td.is-sticky,
.table__el.is-pinned th.table__th.is-sticky {
  left: var(--check-col);
}

/* --- row states ------------------------------------------------------------ */

.table__row:hover .table__td,
.table__row.is-current .table__td,
.table__row:hover .table__check,
.table__row.is-current .table__check,
.table__row:hover .table__actions,
.table__row.is-current .table__actions {
  background: var(--row-hover);
}

.table__row.is-selected .table__td,
.table__row.is-selected .table__check,
.table__row.is-selected .table__actions {
  background: var(--row-selected);
}

.table__state {
  padding: var(--s10) var(--s6);
  text-align: center;
}

.table__state :deep(.empty) {
  margin: 0 auto;
}

/* Indeterminate line while rows are being replaced. */
.table__loading {
  position: absolute;
  left: 0;
  right: 0;
  top: 0;
  height: 2px;
  overflow: hidden;
  pointer-events: none;
  z-index: 5;
}

.table__loading::after {
  content: "";
  position: absolute;
  top: 0;
  left: -40%;
  width: 40%;
  height: 100%;
  background: var(--accent);
  border-radius: 999px;
  animation: table-slide 1.1s var(--ease) infinite;
}

@media (prefers-reduced-motion: reduce) {
  .table__loading::after {
    animation-duration: 6s;
  }
}

@keyframes table-slide {
  to {
    left: 100%;
  }
}

.skeleton {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
}

.skeleton__bar {
  display: block;
  height: 14px;
  border-radius: var(--r-xs);
  background: var(--bg-fill);
  animation: skeleton-pulse 1.3s ease-in-out infinite;
}

@media (prefers-reduced-motion: reduce) {
  .skeleton__bar {
    animation: none;
    opacity: 0.7;
  }
}

@keyframes skeleton-pulse {
  50% {
    opacity: 0.45;
  }
}
</style>
