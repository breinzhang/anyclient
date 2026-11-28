<script setup lang="ts" generic="T extends object">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, useSlots, watch } from "vue";
import AppCheckbox from "./AppCheckbox.vue";
import AppIcon from "./AppIcon.vue";

// Line-less data table. Columns are declared, cells are customised through
// `#cell-<key>` slots, and an optional `#actions` slot adds a trailing column
// pinned to the right whose content is revealed on row hover (design spec
// §4). Header sorts on click; a column marked `sticky` stays pinned on the
// left. macOS overlay scrollbars are invisible until a scroll starts, so a
// thin own-made bar shows that the table continues to the side and drags it.
export interface TableColumn<T = unknown> {
  key: string;
  title: string;
  width?: string;
  minWidth?: string;
  align?: "left" | "right";
  sortable?: boolean;
  mono?: boolean;
  /** Keep pinned to the left edge while the table scrolls horizontally. */
  sticky?: boolean;
  /** A row's identity column: darker header, medium-weight values. */
  primary?: boolean;
  /** What to compare when the cell renders something other than the raw value. */
  sortValue?: (row: T) => string | number;
}

const props = withDefaults(
  defineProps<{
    columns: ReadonlyArray<TableColumn<T>>;
    rows: T[];
    rowKey: (row: T) => string;
    loading?: boolean;
    selectable?: boolean;
    /** Rows that may be checked; defaults to every row. */
    selectableRow?: (row: T) => boolean;
    selected?: string[];
    /** Row key of the row the user last clicked; keeps its actions in view. */
    current?: string | null;
    label?: string;
  }>(),
  { selected: () => [] }
);

const emit = defineEmits<{
  (e: "update:selected", keys: string[]): void;
  (e: "row-click", row: T): void;
  (e: "row-open", row: T): void;
}>();

const slots = useSlots();
const hasActions = computed(() => !!slots.actions);

// --- sorting ----------------------------------------------------------------

const sortKey = ref<string | null>(null);
const sortDir = ref<1 | -1>(1);

const sorted = computed(() => {
  if (!sortKey.value) return props.rows;
  const col = props.columns.find((c) => c.key === sortKey.value);
  if (!col) return props.rows;
  const dir = sortDir.value;
  const text = (v: unknown) => (typeof v === "number" ? v : String(v ?? ""));
  const raw = (row: T) =>
    col.sortValue ? col.sortValue(row) : (row as Record<string, unknown>)[col.key];
  return [...props.rows].sort((a, b) => {
    const av = text(raw(a));
    const bv = text(raw(b));
    const cmp = typeof av === "number" && typeof bv === "number" ? av - bv : String(av).localeCompare(String(bv));
    return cmp * dir;
  });
});

function toggleSort(col: TableColumn<T>) {
  if (!col.sortable) return;
  if (sortKey.value !== col.key) {
    sortKey.value = col.key;
    sortDir.value = 1;
  } else if (sortDir.value === 1) {
    sortDir.value = -1;
  } else {
    sortKey.value = null;
  }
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

// --- horizontal scrollbar ---------------------------------------------------

const wrap = ref<HTMLElement | null>(null);
const bar = ref<HTMLElement | null>(null);
// Thumb position and length as fractions of the track.
const sx = reactive({ visible: false, left: 0, size: 1 });
let dragging = false;
let observer: ResizeObserver | null = null;

function syncBar() {
  const w = wrap.value;
  if (!w) return;
  const sw = w.scrollWidth;
  const cw = w.clientWidth;
  sx.visible = sw > cw + 1;
  if (!sx.visible) return;
  sx.size = Math.max(0.04, cw / sw);
  sx.left = w.scrollLeft / sw;
}

/** Pointer x on the track → scrollLeft that centres the thumb there. */
function seek(clientX: number) {
  const w = wrap.value;
  const b = bar.value;
  if (!w || !b) return;
  const r = b.getBoundingClientRect();
  const half = (r.width * sx.size) / 2;
  const frac = Math.min(1, Math.max(0, (clientX - r.left - half) / r.width));
  w.scrollLeft = frac * w.scrollWidth;
}

function onBarDown(e: PointerEvent) {
  if (e.button !== 0) return;
  dragging = true;
  bar.value?.setPointerCapture(e.pointerId);
  seek(e.clientX);
}

function onBarMove(e: PointerEvent) {
  if (dragging) seek(e.clientX);
}

function onBarUp(e: PointerEvent) {
  dragging = false;
  if (bar.value?.hasPointerCapture(e.pointerId)) bar.value.releasePointerCapture(e.pointerId);
}

onMounted(() => {
  observer = new ResizeObserver(syncBar);
  if (wrap.value) observer.observe(wrap.value);
  syncBar();
});

onBeforeUnmount(() => observer?.disconnect());

// New rows or columns change how wide the content is.
watch(
  () => [props.rows, props.columns, slots.actions],
  () => void nextTick(syncBar)
);

function styleOf(col: TableColumn<T>) {
  return {
    width: col.width,
    minWidth: col.minWidth,
    textAlign: col.align ?? "left",
  };
}
</script>

<template>
  <div class="table" :class="{ 'is-selectable': selectable }">
    <div ref="wrap" class="table-wrap" :aria-busy="loading || undefined" @scroll.passive="syncBar">
      <table class="table__el" :class="{ 'is-pinned': selectable }">
        <thead>
          <tr>
            <th v-if="selectable" class="table__check">
              <span v-if="rowKeys.length > 0" class="table__check-box">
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
              class="table__th"
              :class="[
                `is-align-${col.align ?? 'left'}`,
                { 'is-sticky': col.sticky, 'is-sortable': col.sortable, 'is-primary': col.primary },
              ]"
              :style="styleOf(col)"
              :aria-sort="sortKey === col.key ? (sortDir === 1 ? 'ascending' : 'descending') : undefined"
              @click="toggleSort(col)"
            >
              <span class="table__th-inner">
                {{ col.title }}
                <AppIcon
                  v-if="col.sortable"
                  :name="sortKey === col.key && sortDir === -1 ? 'chevronUp' : 'chevronDown'"
                  :size="16"
                  class="table__sort"
                  :class="{ 'is-on': sortKey === col.key }"
                />
              </span>
            </th>
            <th v-if="hasActions" class="table__actions" />
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading && rows.length === 0">
            <td :colspan="columns.length + (selectable ? 1 : 0) + (hasActions ? 1 : 0)" class="table__state">
              <div class="skeleton">
                <span v-for="i in 4" :key="i" class="skeleton__bar" :style="{ width: `${72 - i * 9}%` }" />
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
              <span v-if="canSelect(row)" class="table__check-box">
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
              <!-- A provided cell slot owns the cell completely: when it renders
                   nothing, the cell stays empty instead of falling back to the raw value. -->
              <slot :name="`cell-${col.key}`" :row="row" :value="(row as Record<string, unknown>)[col.key]">
                <template v-if="!slots[`cell-${col.key}`]">
                  {{ (row as Record<string, unknown>)[col.key] }}
                </template>
              </slot>
            </td>
            <td v-if="hasActions" class="table__actions" @click.stop>
              <span class="reveal" :class="{ 'is-visible': current != null && rowKey(row) === current }">
                <slot name="actions" :row="row" />
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="loading" class="table__loading" aria-hidden="true" />

    <div
      v-if="sx.visible"
      ref="bar"
      class="table__scrollbar"
      role="scrollbar"
      aria-orientation="horizontal"
      :aria-valuenow="Math.round(sx.left * 100)"
      aria-valuemin="0"
      aria-valuemax="100"
      @pointerdown="onBarDown"
      @pointermove="onBarMove"
      @pointerup="onBarUp"
      @pointercancel="onBarUp"
    >
      <span class="table__thumb" :style="{ left: `${sx.left * 100}%`, width: `${sx.size * 100}%` }" />
    </div>
  </div>
</template>

<style scoped>
.table {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  border: 1px solid var(--hairline);
  border-radius: var(--r-md);
  background: var(--bg);
  overflow: hidden;
}

.table-wrap {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.table__el {
  --check-col: 44px;
  --row-zebra: color-mix(in srgb, var(--bg-sidebar) 45%, var(--bg));
  --row-selected: color-mix(in srgb, var(--accent) 9%, var(--bg));
  width: max-content;
  min-width: 100%;
  border-collapse: separate;
  border-spacing: 0;
}

.table__th,
.table__td {
  padding: 8px 14px;
  text-align: left;
  vertical-align: middle;
  white-space: nowrap;
}

.table__th {
  position: sticky;
  top: 0;
  z-index: 2;
  height: 40px;
  background: var(--bg-sidebar);
  border-bottom: 1px solid var(--border);
  font-size: 12.5px;
  font-weight: 600;
  letter-spacing: 0.01em;
  color: var(--text-2);
}

.table__th-inner {
  display: inline-flex;
  align-items: center;
  gap: var(--s1);
}

.table__th.is-primary {
  color: var(--text);
}

.table__td {
  height: 40px;
  font-size: 13.5px;
  border-bottom: 1px solid var(--hairline);
  background: var(--bg);
  /* Cap any one column so a long value cannot push the rest off screen. */
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: background-color var(--dur-fast) var(--ease);
}

.table__td.is-align-right {
  font-variant-numeric: tabular-nums;
}

.table__td.is-primary {
  font-weight: 500;
}

/* Allow wrapping only where a cell opts in (long keys, free text). */
.table__td :deep(.wrap) {
  white-space: normal;
  overflow-wrap: anywhere;
}

.table__th.is-sortable {
  cursor: default;
  user-select: none;
}

.table__th.is-sortable:hover {
  color: var(--text);
}

.table__sort {
  color: var(--text-2);
  opacity: 0;
  transition: opacity var(--dur-fast) var(--ease);
}

.table__th.is-sortable:hover .table__sort,
.table__sort.is-on {
  opacity: 1;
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
}

th.table__check {
  height: 40px;
  border-bottom: 1px solid var(--border);
  background: var(--bg-sidebar);
}

td.table__check {
  height: 40px;
  border-bottom: 1px solid var(--hairline);
  background: var(--bg);
  transition: background-color var(--dur-fast) var(--ease);
}

.table__check-box {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  vertical-align: middle;
  line-height: 0;
}

/* Row actions stay in reach while the table scrolls sideways. */
.table__actions {
  position: sticky;
  right: 0;
  width: var(--check-col);
  min-width: var(--check-col);
  padding: 0 var(--s2) !important;
  text-align: right;
  vertical-align: middle;
  box-shadow: inset 1px 0 0 var(--hairline);
}

th.table__actions {
  height: 40px;
  border-bottom: 1px solid var(--border);
  background: var(--bg-sidebar);
}

td.table__actions {
  height: 40px;
  border-bottom: 1px solid var(--hairline);
  background: var(--bg);
  transition: background-color var(--dur-fast) var(--ease);
}

.table__actions .reveal {
  display: inline-flex;
  justify-content: flex-end;
}

/* Everything pinned needs an opaque background over the cells scrolling
   beneath it — the translucent hover tints would let them show through. */
.table__check,
.table__td.is-sticky {
  position: sticky;
  left: 0;
  z-index: 1;
}

.table__td.is-sticky,
th.table__th.is-sticky {
  box-shadow: inset -1px 0 0 var(--hairline);
}

/* Stacking: pinned body cells < header cells < pinned header cells < header corners. */
th.table__th.is-sticky {
  z-index: 3;
}

th.table__check,
th.table__actions {
  z-index: 4;
}

.table__el.is-pinned .table__td.is-sticky,
.table__el.is-pinned th.table__th.is-sticky {
  left: var(--check-col);
}

/* --- row states ------------------------------------------------------------ */

.table__row:nth-child(even) .table__td,
.table__row:nth-child(even) .table__check,
.table__row:nth-child(even) .table__actions {
  background: var(--row-zebra);
}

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

.table__row:last-child .table__td,
.table__row:last-child .table__check,
.table__row:last-child .table__actions {
  border-bottom: none;
}

.table__state {
  padding: var(--s12) var(--s6);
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
  border-radius: 2px;
  animation: table-slide 1.1s var(--ease) infinite;
}

@keyframes table-slide {
  to {
    left: 100%;
  }
}

/* --- own horizontal scrollbar ---------------------------------------------- */

.table__scrollbar {
  position: relative;
  flex: none;
  height: var(--s3);
  border-top: 1px solid var(--hairline);
  background: var(--bg);
  cursor: default;
  touch-action: none;
}

.table__thumb {
  position: absolute;
  top: var(--s1);
  height: var(--s1);
  border-radius: var(--r-sm);
  background: var(--border);
  transition: background-color var(--dur-fast) var(--ease);
}

.table__scrollbar:hover .table__thumb,
.table__scrollbar:active .table__thumb {
  background: var(--text-2);
}

.skeleton {
  display: flex;
  flex-direction: column;
  gap: var(--s5);
}

.skeleton__bar {
  display: block;
  height: var(--s4);
  border-radius: var(--r-sm);
  background: var(--bg-fill);
  animation: skeleton-pulse 1.3s ease-in-out infinite;
}

@keyframes skeleton-pulse {
  50% {
    opacity: 0.45;
  }
}
</style>
