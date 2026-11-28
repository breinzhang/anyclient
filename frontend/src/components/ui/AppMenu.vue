<script setup lang="ts">
import { ref } from "vue";
import Popover from "./Popover.vue";
import MenuNode from "./MenuNode.vue";
import type { MenuItem } from "../../lib/menu";

// Anchored dropdown. Pass `anchor` (the trigger element) and drive `open`
// with v-model — see useAnchoredMenu() for the usual wiring.
const props = withDefaults(
  defineProps<{
    open: boolean;
    anchor: HTMLElement | null;
    items: MenuItem[];
    placement?: "bottom-start" | "bottom-end";
  }>(),
  { placement: "bottom-start" }
);

const emit = defineEmits<{
  (e: "update:open", v: boolean): void;
  (e: "select", item: MenuItem): void;
}>();

const rootNode = ref<InstanceType<typeof MenuNode> | null>(null);

function close() {
  emit("update:open", false);
}

function select(item: MenuItem) {
  close();
  item.onSelect?.();
  emit("select", item);
}

// Focus the first row once the panel is on screen so arrow keys work right
// away; pointer-opened menus do not paint a focus ring for programmatic focus.
function focusFirst() {
  rootNode.value?.focusFirst();
}
</script>

<template>
  <Popover
    :open="open"
    :anchor="anchor"
    :placement="placement"
    @update:open="emit('update:open', $event)"
    @placed="focusFirst"
  >
    <MenuNode ref="rootNode" :items="items" root @select="select" @leave="close" />
  </Popover>
</template>
