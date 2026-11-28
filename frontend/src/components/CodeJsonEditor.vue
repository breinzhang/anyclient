<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { EditorView, keymap } from "@codemirror/view";
import { EditorState } from "@codemirror/state";
import { basicSetup } from "codemirror";
import { json } from "@codemirror/lang-json";
import { indentWithTab } from "@codemirror/commands";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { tags } from "@lezer/highlight";
import { dynamoStream } from "../lib/cmDynamo";

// CodeMirror 6 host for the item editor. Highlighting is monochrome — weight
// and the two text greys carry the structure, and the accent is reserved for
// DynamoDB type tags (S, N, BOOL …), i.e. the data that decides how a value is
// stored.
const props = defineProps<{
  modelValue: string;
  lang: "json" | "dynamo";
  readonly?: boolean;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: string): void }>();

const host = ref<HTMLDivElement | null>(null);
let view: EditorView | null = null;

// The stream parser labels DynamoDB type tags as "keyword".
const monoHighlight = HighlightStyle.define([
  { tag: tags.propertyName, fontWeight: "500", color: "var(--text)" },
  { tag: tags.string, color: "var(--text)" },
  { tag: [tags.number, tags.bool, tags.null], color: "var(--text-2)" },
  { tag: tags.keyword, color: "var(--accent)", fontWeight: "500" },
  { tag: [tags.punctuation, tags.bracket], color: "var(--text-2)" },
]);

const theme = EditorView.theme({
  "&": { height: "100%", fontSize: "14px", backgroundColor: "transparent" },
  ".cm-scroller": { fontFamily: "var(--font-mono)", lineHeight: "24px", overflow: "auto" },
  ".cm-content": { padding: "0", caretColor: "var(--text)" },
  ".cm-line": { padding: "0 var(--s5)" },
  ".cm-gutters": {
    backgroundColor: "transparent",
    color: "var(--text-2)",
    border: "none",
    paddingLeft: "var(--s3)",
  },
  ".cm-activeLineGutter": { backgroundColor: "transparent", color: "var(--text)" },
  ".cm-activeLine": { backgroundColor: "var(--bg-hover)" },
  "&.cm-focused .cm-cursor": { borderLeftColor: "var(--text)" },
  ".cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection": {
    backgroundColor: "var(--accent-soft)",
  },
  ".cm-matchingBracket, &.cm-focused .cm-matchingBracket": {
    backgroundColor: "var(--bg-active)",
    outline: "none",
  },
});

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    doc: props.modelValue,
    extensions: [
      basicSetup,
      keymap.of([indentWithTab]),
      props.lang === "json" ? json() : dynamoStream,
      syntaxHighlighting(monoHighlight),
      EditorView.editable.of(!props.readonly),
      EditorState.readOnly.of(!!props.readonly),
      theme,
      EditorView.updateListener.of((u) => {
        if (u.docChanged) emit("update:modelValue", u.state.doc.toString());
      }),
    ],
  });
});

// External re-renders (tab switches) replace the document wholesale.
watch(
  () => props.modelValue,
  (v) => {
    if (view && v !== view.state.doc.toString()) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: v } });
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
  height: 100%;
  overflow: hidden;
}
</style>
