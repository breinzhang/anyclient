<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import AppIcon from "./AppIcon.vue";
import type { MenuItem } from "../../lib/menu";

// One level of a dropdown menu. Levels nest by rendering <MenuNode> inside
// each parent <li>, so a submenu is flush with its parent row and every level
// runs the same hover logic: expand after OPEN_DELAY, collapse CLOSE_DELAY
// after the pointer leaves, and hold while the pointer is inside the "safe
// triangle" between its last position and the submenu's near edge.
const props = withDefaults(defineProps<{ items: MenuItem[]; root?: boolean }>(), {
  root: false,
});

const emit = defineEmits<{
  (e: "select", item: MenuItem): void;
  /** root only — the pointer left the whole menu for longer than LEAVE_DELAY */
  (e: "leave"): void;
  /** nested only — the keyboard asked the parent to fold this list */
  (e: "close-parent"): void;
}>();

const OPEN_DELAY = 150;
const CLOSE_DELAY = 250;
const LEAVE_DELAY = 300;
const VIEWPORT_PAD = 8;

type Pt = { x: number; y: number };
type Timer = ReturnType<typeof setTimeout> | undefined;

const ulEl = ref<HTMLUListElement | null>(null);
const liEls = new Map<string, HTMLLIElement>();
const byKey = new Map<string, MenuItem>();

const openKey = ref<string | null>(null);
const flipped = ref(new Set<string>());
const shifts = reactive<Record<string, number>>({});

let lastIn: Pt | null = null; // pointer position when it was last over the open item
let openTimer: Timer;
let openPending: string | null = null;
let closeTimer: Timer;
let leaveTimer: Timer;
const hoverPos = new Map<string, Pt>(); // last pointer position seen over each row

const keyOf = (it: MenuItem) => it.id ?? it.label ?? "";
const hasChildren = (it: MenuItem) => !!it.children?.length;

// Rows reserve a leading column when any sibling carries an icon or a tick.
const hasLead = computed(() => props.items.some((it) => it.icon || it.checked !== undefined));

// overflow:auto clips the submenus that fly out of a list, so only a list
// with nothing nested inside it may scroll.
const scrolls = computed(() => !props.root && !props.items.some(hasChildren));

for (const it of props.items) byKey.set(keyOf(it), it);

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

/**
 * Expand row k. `from` is where the pointer was when the row was chosen.
 * Geometry is measured here rather than at mount: the popover is positioned
 * one paint after its content mounts, so early measurements would be stale.
 */
function expand(k: string, from: Pt | null) {
  clearOpen();
  clearClose();
  if (openKey.value === k) return;
  layout(k);
  openKey.value = k;
  lastIn = from;
}

function fold() {
  clearOpen();
  clearClose();
  openKey.value = null;
  lastIn = null;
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

function scheduleLeave() {
  if (leaveTimer || !props.root) return;
  leaveTimer = setTimeout(() => {
    leaveTimer = undefined;
    emit("leave");
  }, LEAVE_DELAY);
}

function cancelLeave() {
  clearTimeout(leaveTimer);
  leaveTimer = undefined;
}

// --- geometry ---------------------------------------------------------------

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

/**
 * The pointer just left the open item somewhere other than its submenu. If it
 * is heading into the triangle spanned by its exit point and the submenu's
 * near edge, it is on its way there: keep the submenu and ignore the rows
 * it crosses on the way.
 */
function inSafeTriangle(p: Pt, li: HTMLLIElement): boolean {
  if (!lastIn) return false;
  const sub = li.querySelector(":scope > ul");
  if (!sub) return false;
  const r = sub.getBoundingClientRect();
  const edgeX = flipped.value.has(openKey.value ?? "") ? r.right : r.left;
  return inTriangle(p, lastIn, { x: edgeX, y: r.top }, { x: edgeX, y: r.bottom });
}

/** Pick the side with room and keep the submenu inside the viewport. */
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

// --- pointer ----------------------------------------------------------------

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
        lastIn = p;
        clearOpen();
        clearClose();
        return;
      }
      if (openLi.contains(target)) {
        clearClose();
        return;
      }
      // On the way to the submenu: hold it, and don't arm the rows crossed.
      if (inSafeTriangle(p, openLi)) return;
      scheduleClose();
    }
  }

  const hovered = k !== null ? byKey.get(k) : undefined;
  if (hovered && hasChildren(hovered) && k !== openKey.value) scheduleOpen(k as string);
  else clearOpen();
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

// --- keyboard ---------------------------------------------------------------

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
  if (!focused) return; // the key belongs to a nested level
  // Microtasks run between listener callbacks: by the time this event reaches
  // an ancestor list, focus may already have moved into that ancestor. A key
  // handled here is therefore never passed up.
  e.stopPropagation();
  const buttons = directButtons();
  const i = buttons.indexOf(focused);
  const it = byKey.get(focused.parentElement?.dataset.key ?? "");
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
  cancelLeave();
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
    @mouseenter="cancelLeave"
    @mouseleave="root ? scheduleLeave() : scheduleClose()"
    @keydown="onKeydown"
  >
    <li
      v-for="it in items"
      :key="keyOf(it)"
      :ref="setLi(keyOf(it))"
      class="menu-item"
      :class="{
        'is-open': openKey === keyOf(it),
        'is-flipped': flipped.has(keyOf(it)),
        'is-info': it.info,
        'is-group-start': it.separator,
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
          <AppIcon v-if="it.checked" name="check" :size="16" class="menu-check" />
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
  </ul>
</template>

<style scoped>
.menu {
  min-width: 208px;
  padding: var(--s2);
}

.menu--root {
  position: relative;
}

/* Submenus are always laid out (hidden) so their size is known before they open. */
.menu--sub {
  position: absolute;
  top: 0;
  left: 100%;
  z-index: 1;
  border-radius: var(--r-lg);
  background: var(--bg-menu);
  box-shadow: var(--shadow-float);
  visibility: hidden;
  opacity: 0;
  pointer-events: none;
  transform: translateY(var(--shift, 0));
  transition: opacity var(--dur-fast) var(--ease);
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

.menu-item.is-group-start {
  margin-top: var(--s3);
}

.menu-btn {
  display: flex;
  align-items: center;
  gap: var(--s3);
  width: 100%;
  height: var(--control-h);
  padding: 0 var(--s3);
  border-radius: var(--r-sm);
  font-size: 14px;
  font-weight: 400;
  color: var(--text);
  text-align: left;
  white-space: nowrap;
  transition: background-color var(--dur-fast) var(--ease);
}

.menu-btn:hover:not(:disabled),
.menu-btn:focus-visible {
  background: var(--bg-hover);
}

.menu-item.is-info .menu-btn {
  color: var(--text-2);
  cursor: default;
}

.menu-item.is-info .menu-btn:hover {
  background: transparent;
}

.menu-btn:disabled {
  opacity: 0.36;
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
  margin-right: calc(-1 * var(--s1));
}
</style>
