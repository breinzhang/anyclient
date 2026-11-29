<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import AppIcon from "./AppIcon.vue";
import type { MenuItem } from "../../lib/menu";

const props = withDefaults(defineProps<{ items: MenuItem[]; root?: boolean }>(), {
  root: false,
});

const emit = defineEmits<{
  (e: "select", item: MenuItem): void;
  (e: "close-parent"): void;
}>();

const OPEN_DELAY = 150;
const CLOSE_DELAY = 250;
const VIEWPORT_PAD = 8;

type Pt = { x: number; y: number };
type Timer = ReturnType<typeof setTimeout> | undefined;

const ulEl = ref<HTMLUListElement | null>(null);
const liEls = new Map<string, HTMLLIElement>();

const openKey = ref<string | null>(null);
const flipped = ref(new Set<string>());
const shifts = reactive<Record<string, number>>({});

let anchorPt: Pt | null = null;
let openTimer: Timer;
let openPending: string | null = null;
let closeTimer: Timer;
let safeStallTimer: Timer;
const hoverPos = new Map<string, Pt>();

const keyOf = (it: MenuItem) => it.id ?? it.label ?? "";
const hasChildren = (it: MenuItem) => !!it.children?.length;
const byKey = computed(() => new Map(props.items.map((it) => [keyOf(it), it])));
const hasLead = computed(() => props.items.some((it) => it.icon || it.checked !== undefined));
const scrolls = computed(() => !props.root && !props.items.some(hasChildren));

const setLi = (k: string) => (el: unknown) => {
  if (el instanceof HTMLLIElement) liEls.set(k, el);
  else liEls.delete(k);
};

function clearOpen() {
  clearTimeout(openTimer);
  openTimer = undefined;
  openPending = null;
}

function clearClose() {
  clearTimeout(closeTimer);
  closeTimer = undefined;
}

function clearSafeStall() {
  clearTimeout(safeStallTimer);
  safeStallTimer = undefined;
}

function expand(k: string, from: Pt | null) {
  clearOpen();
  clearClose();
  clearSafeStall();
  if (openKey.value === k) return;
  layout(k);
  openKey.value = k;
  anchorPt = from;
}

function fold() {
  clearOpen();
  clearClose();
  clearSafeStall();
  openKey.value = null;
  anchorPt = null;
}

function scheduleOpen(k: string) {
  if (openPending === k) return;
  clearOpen();
  openPending = k;
  openTimer = setTimeout(() => expand(k, hoverPos.get(k) ?? null), OPEN_DELAY);
}

function scheduleClose() {
  if (closeTimer || openKey.value === null) return;
  closeTimer = setTimeout(fold, CLOSE_DELAY);
}

function sign(px: number, py: number, a: Pt, b: Pt) {
  return (px - b.x) * (a.y - b.y) - (a.x - b.x) * (py - b.y);
}

function inTriangle(p: Pt, a: Pt, b: Pt, c: Pt) {
  const d1 = sign(p.x, p.y, a, b);
  const d2 = sign(p.x, p.y, b, c);
  const d3 = sign(p.x, p.y, c, a);
  const neg = d1 < 0 || d2 < 0 || d3 < 0;
  const pos = d1 > 0 || d2 > 0 || d3 > 0;
  return !(neg && pos);
}

function inSafeTriangle(p: Pt, li: HTMLLIElement): boolean {
  if (!anchorPt) return false;
  const sub = li.querySelector(":scope > ul");
  if (!sub) return false;
  const r = sub.getBoundingClientRect();
  const edgeX = flipped.value.has(openKey.value ?? "") ? r.right : r.left;
  return inTriangle(p, anchorPt, { x: edgeX, y: r.top - 4 }, { x: edgeX, y: r.bottom + 4 });
}

function layout(k: string) {
  const li = liEls.get(k);
  const sub = li?.querySelector<HTMLElement>(":scope > ul");
  if (!li || !sub) return;
  const r = li.getBoundingClientRect();
  const w = sub.offsetWidth;
  const flip = r.right + w > window.innerWidth - VIEWPORT_PAD && r.left - w >= VIEWPORT_PAD;
  if (flip !== flipped.value.has(k)) {
    const next = new Set(flipped.value);
    if (flip) next.add(k);
    else next.delete(k);
    flipped.value = next;
  }
  const top = r.top + sub.offsetTop;
  const bottom = top + sub.offsetHeight;
  let dy = 0;
  if (bottom > window.innerHeight - VIEWPORT_PAD) dy = window.innerHeight - VIEWPORT_PAD - bottom;
  if (top + dy < VIEWPORT_PAD) dy = VIEWPORT_PAD - top;
  shifts[k] = dy;
}

function layoutAll() {
  for (const it of props.items) if (hasChildren(it)) layout(keyOf(it));
}

function onResize() {
  layoutAll();
}

function onMove(e: MouseEvent) {
  const target = e.target as Element;
  const li = target.closest("li");
  const direct = li && li.parentElement === ulEl.value ? li : null;
  const k = direct?.dataset.key ?? null;
  const p = { x: e.clientX, y: e.clientY };
  if (k !== null) hoverPos.set(k, p);

  if (openKey.value !== null) {
    const openLi = liEls.get(openKey.value);
    if (openLi) {
      if (direct === openLi) {
        anchorPt = p;
        clearOpen();
        clearClose();
        clearSafeStall();
        return;
      }
      if (openLi.contains(target)) {
        clearClose();
        clearSafeStall();
        return;
      }
      if (inSafeTriangle(p, openLi)) {
        const isFlipped = flipped.value.has(openKey.value);
        if (!anchorPt || (isFlipped ? p.x < anchorPt.x : p.x > anchorPt.x)) {
          anchorPt = p;
        }
        clearClose();
        clearOpen();
        clearSafeStall();
        safeStallTimer = setTimeout(() => {
          safeStallTimer = undefined;
          fold();
          const stalled = k !== null ? byKey.value.get(k) : undefined;
          if (stalled && hasChildren(stalled) && k !== null) {
            expand(k, hoverPos.get(k) ?? p);
          }
        }, CLOSE_DELAY);
        return;
      }
      clearSafeStall();
      scheduleClose();
    }
  }

  const hovered = k !== null ? byKey.value.get(k) : undefined;
  if (hovered && hasChildren(hovered) && k !== openKey.value) scheduleOpen(k as string);
  else clearOpen();
}

function onMouseEnter() {
  clearClose();
}

function onMouseLeave() {
  clearOpen();
  clearSafeStall();
  scheduleClose();
}

function onClick(it: MenuItem) {
  if (it.disabled || it.info) return;
  const k = keyOf(it);
  if (hasChildren(it)) {
    if (openKey.value === k) fold();
    else expand(k, null);
    return;
  }
  emit("select", it);
}

function directButtons(): HTMLButtonElement[] {
  return Array.from(ulEl.value?.querySelectorAll<HTMLButtonElement>(":scope > li > button:not(:disabled)") ?? []);
}

function focusFirst() {
  directButtons()[0]?.focus();
}

function focusInSub(k: string) {
  void nextTick(() => {
    layout(k);
    liEls.get(k)
      ?.querySelector<HTMLButtonElement>(":scope > ul > li > button:not(:disabled)")
      ?.focus();
  });
}

function foldChild(k: string) {
  if (openKey.value !== k) return;
  fold();
  void nextTick(() => liEls.get(k)?.querySelector<HTMLButtonElement>(":scope > button")?.focus());
}

function onKeydown(e: KeyboardEvent) {
  const focused = ulEl.value?.querySelector<HTMLButtonElement>(":scope > li > button:focus");
  if (!focused) return;
  e.stopPropagation();
  const buttons = directButtons();
  const i = buttons.indexOf(focused);
  const it = byKey.value.get(focused.parentElement?.dataset.key ?? "");
  switch (e.key) {
    case "ArrowDown":
      e.preventDefault();
      buttons[(i + 1) % buttons.length]?.focus();
      break;
    case "ArrowUp":
      e.preventDefault();
      buttons[(i - 1 + buttons.length) % buttons.length]?.focus();
      break;
    case "ArrowRight":
      if (it && hasChildren(it)) {
        e.preventDefault();
        expand(keyOf(it), null);
        focusInSub(keyOf(it));
      }
      break;
    case "ArrowLeft":
      if (!props.root) {
        e.preventDefault();
        emit("close-parent");
      }
      break;
    case "Escape":
      if (!props.root) {
        e.preventDefault();
        emit("close-parent");
      }
      break;
    case "Home":
      e.preventDefault();
      buttons[0]?.focus();
      break;
    case "End":
      e.preventDefault();
      buttons[buttons.length - 1]?.focus();
      break;
  }
}

onMounted(() => {
  requestAnimationFrame(layoutAll);
  window.addEventListener("resize", onResize);
});

onBeforeUnmount(() => {
  fold();
  window.removeEventListener("resize", onResize);
});

defineExpose({ focusFirst });
</script>

<template>
  <ul
    ref="ulEl"
    class="menu"
    :class="[root ? 'menu--root' : 'menu--sub', { 'menu--scroll': scrolls }]"
    role="menu"
    @mousemove="onMove"
    @mouseenter="onMouseEnter"
    @mouseleave="onMouseLeave"
    @keydown="onKeydown"
  >
    <template v-for="(it, idx) in items" :key="keyOf(it)">
      <li v-if="it.separator && idx > 0" role="none" class="menu-sep-row">
        <hr class="menu-sep" />
      </li>
      <li
        :ref="setLi(keyOf(it))"
        role="none"
        class="menu-item"
        :class="{
          'is-open': openKey === keyOf(it),
          'is-flipped': flipped.has(keyOf(it)),
          'is-info': it.info,
          'is-danger': it.danger,
        }"
        :data-key="keyOf(it)"
        :style="{ '--shift': `${shifts[keyOf(it)] ?? 0}px` }"
      >
        <button
          type="button"
          class="menu-btn"
          role="menuitem"
          :disabled="it.disabled"
          :aria-haspopup="hasChildren(it) || undefined"
          :aria-expanded="hasChildren(it) ? openKey === keyOf(it) : undefined"
          tabindex="-1"
          @click="onClick(it)"
        >
          <span v-if="hasLead" class="menu-lead">
            <AppIcon v-if="it.checked" name="check" class="menu-check" />
            <AppIcon v-else-if="it.icon" :name="it.icon" />
          </span>
          <span class="menu-label">{{ it.label }}</span>
          <AppIcon v-if="hasChildren(it)" name="chevronRight" class="menu-arrow" />
        </button>
        <MenuNode
          v-if="hasChildren(it)"
          :items="it.children!"
          @select="emit('select', $event)"
          @close-parent="foldChild(keyOf(it))"
        />
      </li>
    </template>
  </ul>
</template>

<style scoped>
.menu {
  min-width: 184px;
  padding: var(--s1);
}

.menu--root {
  position: relative;
}

.menu--sub {
  position: absolute;
  top: calc(-1 * var(--s1));
  left: 100%;
  z-index: 1;
  border: 1px solid var(--border-subtle);
  border-radius: var(--r-lg);
  background: var(--bg-elevated);
  box-shadow: var(--shadow-float);
  visibility: hidden;
  opacity: 0;
  pointer-events: none;
  transform: translateY(var(--shift, 0));
  transition: opacity var(--dur-fast) var(--ease);
}

.menu--sub::before {
  content: "";
  position: absolute;
  top: 0;
  bottom: 0;
  left: -8px;
  width: var(--s2);
}

.menu-item.is-flipped > .menu--sub::before {
  left: auto;
  right: -8px;
}

.menu--scroll {
  overflow-y: auto;
  max-height: calc(100vh - 16px);
}

.menu-item {
  position: relative;
}

.menu-item.is-open > .menu {
  visibility: visible;
  opacity: 1;
  pointer-events: auto;
}

.menu-item.is-flipped > .menu {
  left: auto;
  right: 100%;
}

.menu-sep-row {
  padding: var(--s1) var(--s1);
}

.menu-sep {
  height: 1px;
  background: var(--border-subtle);
}

.menu-btn {
  display: flex;
  align-items: center;
  gap: var(--s2);
  width: 100%;
  min-block-size: 1.875rem;
  padding: 0.25rem var(--s2);
  border-radius: var(--r-sm);
  font-size: var(--fs-sm);
  font-weight: 400;
  color: var(--text);
  text-align: left;
  white-space: nowrap;
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease);
}

.menu-btn:hover:not(:disabled),
.menu-btn:focus-visible {
  background: var(--bg-hover);
}

.menu-item.is-danger .menu-btn {
  color: var(--danger);
}

.menu-item.is-danger .menu-btn:hover:not(:disabled),
.menu-item.is-danger .menu-btn:focus-visible {
  background: var(--danger-soft);
}

.menu-item.is-danger .menu-lead {
  color: var(--danger);
}

.menu-item.is-info .menu-btn {
  font-size: var(--fs-xs);
  color: var(--text-2);
  cursor: default;
}

.menu-item.is-info .menu-btn:hover {
  background: transparent;
}

.menu-btn:disabled {
  opacity: 0.38;
}

.menu-lead {
  width: var(--icon-frame);
  height: var(--icon-frame);
  display: grid;
  place-items: center;
  flex: none;
  color: var(--text-2);
}

.menu-check {
  color: var(--accent);
}

.menu-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.menu-arrow {
  color: var(--text-2);
  margin-inline-end: calc(-1 * var(--s1));
}
</style>
