<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { EditorView, keymap } from "@codemirror/view";
import { EditorState } from "@codemirror/state";
import { basicSetup } from "codemirror";
import { json } from "@codemirror/lang-json";
import { indentWithTab } from "@codemirror/commands";
import { dynamoStream } from "../lib/cmDynamo";

const props = defineProps<{
  modelValue: string;
  lang: "json" | "dynamo";
  readonly?: boolean;
  height?: string;
}>();
const emit = defineEmits<{ (e: "update:modelValue", v: string): void }>();
const host = ref<HTMLDivElement | null>(null);
let view: EditorView | null = null;

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    doc: props.modelValue,
    extensions: [
      basicSetup,
      keymap.of([indentWithTab]),
      props.lang === "json" ? json() : dynamoStream,
      EditorView.editable.of(!props.readonly),
      EditorState.readOnly.of(!!props.readonly),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) emit("update:modelValue", u.state.doc.toString());
      }),
      EditorView.theme({
        "&": { height: props.height ?? "420px", fontSize: "13px" },
        ".cm-scroller": { overflow: "auto" },
      }),
    ],
  });
});

watch(
  () => props.modelValue,
  (v) => {
    if (view && v !== view.state.doc.toString()) {
      view.dispatch({
        changes: { from: 0, to: view.state.doc.length, insert: v },
      });
    }
  }
);

onBeforeUnmount(() => view?.destroy());
</script>

<template>
  <div ref="host" class="cm-host" />
</template>

<style scoped>
.cm-host {
  border: 1px solid rgba(128, 128, 128, 0.35);
  border-radius: 4px;
  overflow: hidden;
}
</style>
