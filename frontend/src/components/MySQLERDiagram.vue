<script setup lang="ts">
import { computed, ref, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import EmptyState from "./ui/EmptyState.vue";
import { toast } from "../lib/feedback";
import type { ERDiagram, ERRelation, ERTable } from "../../bindings/github.com/brein/awstool/internal/mysqlsvc/models";

const props = defineProps<{
  diagram: ERDiagram | null;
  loading?: boolean;
}>();

const emit = defineEmits<{
  (e: "refresh"): void;
  (e: "select-table", name: string): void;
}>();

const CARD_W = 248;
const HEADER_H = 36;
const ROW_H = 26;
const GAP_X = 76;
const GAP_Y = 48;
const PAD = 40;

const svgRef = ref<SVGSVGElement | null>(null);
const zoom = ref(1);
const panX = ref(0);
const panY = ref(0);
const dragging = ref(false);
const hoveredTable = ref<string | null>(null);
let dragStartX = 0;
let dragStartY = 0;
let panStartX = 0;
let panStartY = 0;

interface TableBox {
  table: ERTable;
  x: number;
  y: number;
  w: number;
  h: number;
  colY: Record<string, number>;
  fkCols: Set<string>;
}

const layout = computed(() => {
  const tables = props.diagram?.tables ?? [];
  const relations = props.diagram?.relations ?? [];
  if (tables.length === 0) {
    return { boxes: [] as TableBox[], edges: [] as { rel: ERRelation; d: string; x1: number; y1: number; x2: number; y2: number; active: boolean }[], width: 800, height: 500 };
  }

  const fkByTable = new Map<string, Set<string>>();
  for (const r of relations) {
    if (!fkByTable.has(r.fromTable)) fkByTable.set(r.fromTable, new Set());
    fkByTable.get(r.fromTable)!.add(r.fromColumn);
  }

  const colsPerRow = Math.max(2, Math.ceil(Math.sqrt(tables.length)));
  const colHeights = new Array<number>(colsPerRow).fill(PAD);
  const boxes: TableBox[] = [];
  const boxMap = new Map<string, TableBox>();

  tables.forEach((tbl, idx) => {
    const colIdx = idx % colsPerRow;
    const cols = tbl.columns ?? [];
    const visibleCols = cols.slice(0, 18);
    const extraRow = cols.length > visibleCols.length ? 1 : 0;
    const h = HEADER_H + Math.max(1, visibleCols.length + extraRow) * ROW_H + 10;
    const x = PAD + colIdx * (CARD_W + GAP_X);
    const y = colHeights[colIdx];
    colHeights[colIdx] += h + GAP_Y;

    const colY: Record<string, number> = {};
    visibleCols.forEach((c, ci) => {
      colY[c.name] = y + HEADER_H + ci * ROW_H + ROW_H / 2 + 4;
    });

    const box: TableBox = {
      table: tbl,
      x,
      y,
      w: CARD_W,
      h,
      colY,
      fkCols: fkByTable.get(tbl.name) ?? new Set(),
    };
    boxes.push(box);
    boxMap.set(tbl.name, box);
  });

  const edges = relations
    .map((rel) => {
      const from = boxMap.get(rel.fromTable);
      const to = boxMap.get(rel.toTable);
      if (!from || !to) return null;

      const y1 = from.colY[rel.fromColumn] ?? from.y + HEADER_H / 2;
      const y2 = to.colY[rel.toColumn] ?? to.y + HEADER_H / 2;

      const fromRight = from.x + from.w <= to.x;
      const toRight = to.x + to.w <= from.x;
      let x1: number;
      let x2: number;
      let c1x: number;
      let c2x: number;

      if (fromRight) {
        x1 = from.x + from.w;
        x2 = to.x;
        const dx = Math.max(36, (x2 - x1) * 0.5);
        c1x = x1 + dx;
        c2x = x2 - dx;
      } else if (toRight) {
        x1 = from.x;
        x2 = to.x + to.w;
        const dx = Math.max(36, (x1 - x2) * 0.5);
        c1x = x1 - dx;
        c2x = x2 + dx;
      } else {
        x1 = from.x + from.w;
        x2 = to.x + to.w;
        const bulge = Math.max(x1, x2) + 44;
        c1x = bulge;
        c2x = bulge;
      }

      const d = `M ${x1} ${y1} C ${c1x} ${y1}, ${c2x} ${y2}, ${x2} ${y2}`;
      const active = hoveredTable.value === rel.fromTable || hoveredTable.value === rel.toTable;
      return { rel, d, x1, y1, x2, y2, active };
    })
    .filter((e): e is NonNullable<typeof e> => e !== null);

  const width = Math.max(820, PAD * 2 + Math.min(tables.length, colsPerRow) * CARD_W + Math.max(0, Math.min(tables.length, colsPerRow) - 1) * GAP_X + 60);
  const height = Math.max(480, Math.max(...colHeights) + PAD);
  return { boxes, edges, width, height };
});

function resetView() {
  zoom.value = 1;
  panX.value = 0;
  panY.value = 0;
}

function zoomBy(delta: number) {
  zoom.value = Math.round(Math.max(0.4, Math.min(2, zoom.value + delta)) * 100) / 100;
}

function onWheel(e: WheelEvent) {
  if (e.ctrlKey || e.metaKey) {
    e.preventDefault();
    zoomBy(e.deltaY < 0 ? 0.1 : -0.1);
  }
}

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return;
  dragging.value = true;
  dragStartX = e.clientX;
  dragStartY = e.clientY;
  panStartX = panX.value;
  panStartY = panY.value;
  (e.target as Element).setPointerCapture(e.pointerId);
}

function onPointerMove(e: PointerEvent) {
  if (!dragging.value) return;
  panX.value = panStartX + (e.clientX - dragStartX);
  panY.value = panStartY + (e.clientY - dragStartY);
}

function onPointerUp() {
  if (!dragging.value) return;
  dragging.value = false;
}

function exportSVG() {
  const svg = svgRef.value;
  if (!svg) return;
  const copy = svg.cloneNode(true) as SVGSVGElement;
  copy.removeAttribute("style");
  const elements = svg.querySelectorAll("*");
  copy.querySelectorAll("*").forEach((node, i) => {
    const style = getComputedStyle(elements[i]);
    for (const property of ["fill", "stroke", "stroke-width", "font-family", "font-size", "font-weight"]) {
      node.setAttribute(property, style.getPropertyValue(property));
    }
  });
  const serialized = new XMLSerializer().serializeToString(copy);
  const blob = new Blob([serialized], { type: "image/svg+xml;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${props.diagram?.database || "schema"}_er.svg`;
  a.click();
  URL.revokeObjectURL(url);
  toast("已导出 ER 关系图 SVG");
}

watch(
  () => props.diagram?.database,
  () => resetView()
);
</script>

<template>
  <section class="er" aria-label="数据库 ER 关系图">
    <div class="detail-head">
      <div class="detail-head__title-wrap">
        <h2 class="t-title detail-head__title">ER 关系图</h2>
        <span v-if="diagram" class="badge badge--mono">
          {{ diagram.tables?.length ?? 0 }} 张表 · {{ diagram.relations?.length ?? 0 }} 条外键
        </span>
      </div>
      <div class="detail-head__actions">
        <AppIconButton icon="minus" label="缩小" size="sm" @click="zoomBy(-0.15)" />
        <span class="er__zoom mono">{{ Math.round(zoom * 100) }}%</span>
        <AppIconButton icon="plus" label="放大" size="sm" @click="zoomBy(0.15)" />
        <AppButton variant="ghost" size="sm" @click="resetView">重置视图</AppButton>
        <AppButton v-if="(diagram?.tables?.length ?? 0) > 0" variant="ghost" size="sm" icon="download" @click="exportSVG">导出 SVG</AppButton>
        <AppButton variant="ghost" size="sm" icon="refresh" :loading="loading" @click="emit('refresh')">刷新</AppButton>
      </div>
    </div>

    <div v-if="!diagram || (diagram.tables?.length ?? 0) === 0" class="detail-empty">
      <EmptyState
        icon="layers"
        title="当前数据库暂无可绘制的表"
        description="选择包含数据表的数据库后自动生成实体关系图与外键连线"
        compact
      />
    </div>

    <div
      v-else
      class="er__viewport"
      :class="{ 'is-dragging': dragging }"
      @wheel="onWheel"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
    >
      <svg
        ref="svgRef"
        class="er__svg"
        :width="layout.width"
        :height="layout.height"
        :viewBox="`0 0 ${layout.width} ${layout.height}`"
        :style="{ transform: `translate(${panX}px, ${panY}px) scale(${zoom})`, transformOrigin: '0 0' }"
      >
        <defs>
          <marker id="er-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M 1 2 L 8 5 L 1 8 z" class="er-marker" />
          </marker>
          <marker id="er-arrow-active" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M 1 2 L 8 5 L 1 8 z" class="er-marker is-active" />
          </marker>
        </defs>

        <!-- Foreign Key Curves -->
        <g class="er-edges">
          <path
            v-for="(edge, idx) in layout.edges"
            :key="idx"
            :d="edge.d"
            class="er-edge"
            :class="{ 'is-active': edge.active }"
            :marker-end="edge.active ? 'url(#er-arrow-active)' : 'url(#er-arrow)'"
          >
            <title>{{ edge.rel.fromTable }}.{{ edge.rel.fromColumn }} → {{ edge.rel.toTable }}.{{ edge.rel.toColumn }}</title>
          </path>
        </g>

        <!-- Table Cards -->
        <g
          v-for="box in layout.boxes"
          :key="box.table.name"
          class="er-card"
          :class="{ 'is-hovered': hoveredTable === box.table.name }"
          @mouseenter="hoveredTable = box.table.name"
          @mouseleave="hoveredTable = null"
          @dblclick.stop="emit('select-table', box.table.name)"
        >
          <rect :x="box.x" :y="box.y" :width="box.w" :height="box.h" rx="8" class="er-card__bg" />
          <path
            :d="`M ${box.x + 8} ${box.y} H ${box.x + box.w - 8} Q ${box.x + box.w} ${box.y} ${box.x + box.w} ${box.y + 8} V ${box.y + HEADER_H} H ${box.x} V ${box.y + 8} Q ${box.x} ${box.y} ${box.x + 8} ${box.y} Z`"
            class="er-card__head"
          />
          <line :x1="box.x" :y1="box.y + HEADER_H" :x2="box.x + box.w" :y2="box.y + HEADER_H" class="er-card__sep" />
          <text :x="box.x + 12" :y="box.y + 23" class="er-card__title">
            {{ box.table.name.length > 26 ? `${box.table.name.slice(0, 25)}…` : box.table.name }}
          </text>

          <g
            v-for="(col, ci) in (box.table.columns ?? []).slice(0, 18)"
            :key="col.name"
            :transform="`translate(${box.x}, ${box.y + HEADER_H + ci * ROW_H + 4})`"
          >
            <text
              v-if="col.key === 'PRI'"
              x="10"
              y="17"
              class="er-col__badge er-col__badge--pk"
            >
              PK
            </text>
            <text
              v-else-if="box.fkCols.has(col.name)"
              x="10"
              y="17"
              class="er-col__badge er-col__badge--fk"
            >
              FK
            </text>
            <text :x="col.key === 'PRI' || box.fkCols.has(col.name) ? 34 : 12" y="17" class="er-col__name">
              {{ col.name.length > 18 ? `${col.name.slice(0, 17)}…` : col.name }}
            </text>
            <text :x="box.w - 10" y="17" text-anchor="end" class="er-col__type">
              {{ col.columnType.length > 14 ? `${col.columnType.slice(0, 13)}…` : col.columnType }}
            </text>
          </g>

          <text
            v-if="(box.table.columns?.length ?? 0) > 18"
            :x="box.x + 12"
            :y="box.y + HEADER_H + 18 * ROW_H + 18"
            class="er-col__type"
          >
            +{{ (box.table.columns?.length ?? 0) - 18 }} 更多列…
          </text>
        </g>
      </svg>
    </div>
  </section>
</template>

<style scoped>
.er {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  min-width: 0;
}

.er__zoom {
  min-width: 44px;
  text-align: center;
  font-size: var(--fs-xs);
  color: var(--text-2);
  font-variant-numeric: tabular-nums;
}

.er__viewport {
  flex: 1;
  min-height: 0;
  overflow: auto;
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-lg);
  background: var(--bg-subtle);
  background-image: radial-gradient(var(--border-subtle) 1px, transparent 1px);
  background-size: 20px 20px;
  cursor: grab;
  user-select: none;
}

.er__viewport.is-dragging {
  cursor: grabbing;
}

.er__svg {
  display: block;
}

.er-edge {
  fill: none;
  stroke: var(--border-control);
  stroke-width: 1.5;
  transition: stroke var(--dur-fast) var(--ease), stroke-width var(--dur-fast) var(--ease);
}

.er-edge.is-active {
  stroke: var(--accent);
  stroke-width: 2.25;
}

.er-marker {
  fill: var(--border-control);
}

.er-marker.is-active {
  fill: var(--accent);
}

.er-card {
  cursor: pointer;
}

.er-card__bg {
  fill: var(--bg);
  stroke: var(--border);
  stroke-width: 1;
  transition: stroke var(--dur-fast) var(--ease);
}

.er-card.is-hovered .er-card__bg {
  stroke: var(--accent);
  stroke-width: 1.5;
}

.er-card__head {
  fill: var(--bg-chrome);
}

.er-card__sep {
  stroke: var(--border-subtle);
  stroke-width: 1;
}

.er-card__title {
  fill: var(--text);
  font-family: var(--font-mono);
  font-size: 12.5px;
  font-weight: 600;
}

.er-col__badge {
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 700;
}

.er-col__badge--pk {
  fill: var(--accent);
}

.er-col__badge--fk {
  fill: var(--warning);
}

.er-col__name {
  fill: var(--text);
  font-family: var(--font-mono);
  font-size: 12px;
}

.er-col__type {
  fill: var(--text-3);
  font-family: var(--font-mono);
  font-size: 11px;
}
</style>
