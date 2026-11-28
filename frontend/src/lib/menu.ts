import { ref } from "vue";
import type { IconName } from "../components/ui/icons";

// Dropdown menu model. `children` makes an item a submenu parent; `onSelect`
// runs when a leaf is picked. `separator` adds breathing room before an item
// instead of drawing a rule.
export interface MenuItem {
  id?: string;
  label?: string;
  icon?: IconName;
  checked?: boolean;
  disabled?: boolean;
  /** A line of information rather than an action: secondary colour, no hover. */
  info?: boolean;
  separator?: boolean;
  children?: MenuItem[];
  onSelect?: () => void;
}

/**
 * Open state for a menu whose trigger is decided at click time, so one
 * <AppMenu> instance can serve every row of a list:
 *
 *   const { open, anchor, toggle } = useAnchoredMenu();
 *   <button @click="toggle($event)">…</button>
 *   <AppMenu v-model:open="open" :anchor="anchor" :items="items" />
 */
export function useAnchoredMenu() {
  const open = ref(false);
  const anchor = ref<HTMLElement | null>(null);

  function toggle(e: Event) {
    const el = e.currentTarget as HTMLElement | null;
    if (open.value && anchor.value === el) {
      open.value = false;
      return;
    }
    anchor.value = el;
    open.value = true;
  }

  function show(e: Event) {
    anchor.value = e.currentTarget as HTMLElement | null;
    open.value = true;
  }

  function close() {
    open.value = false;
  }

  return { open, anchor, toggle, show, close };
}
