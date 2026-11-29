import { ref } from "vue";
import type { IconName } from "../components/ui/icons";

export interface MenuItem {
  id?: string;
  label?: string;
  icon?: IconName;
  checked?: boolean;
  disabled?: boolean;
  danger?: boolean;
  /** A line of information rather than an action: secondary colour, no hover. */
  info?: boolean;
  separator?: boolean;
  children?: MenuItem[];
  onSelect?: () => void;
}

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
