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

const props = defineProps<{
  modelValue: string;
  lang: "json" | "dynamo";
  readonly?: boolean;
}>();

const emit = defineEmits<{ (e: "update:modelValue", v: string): void }>();

const host = ref<HTMLDivElement | null>(null);
let view: EditorView | null = null;

// Accessible syntax highlighting for JSON and DynamoDB type tags.
const semanticHighlight = HighlightStyle.define([
  { tag: tags.propertyName, fontWeight: "600", color: "var(--text)" },
  { tag: tags.string, color: "var(--success)" },
  { tag: tags.number, color: "var(--warning)" },
  { tag: [tags.bool, tags.null], color: "var(--badge-hash-fg)" },
  { tag: tags.keyword, color: "var(--accent)", fontWeight: "600" },
  { tag: [tags.punctuation, tags.bracket], color: "var(--text-2)" },
]);

const theme = EditorView.theme({
  "&": { height: "100%", fontSize: "var(--fs-sm)", backgroundColor: "transparent" },
  ".cm-scroller": { fontFamily: "var(--font-mono)", lineHeight: "1.6", overflow: "auto" },
  ".cm-content": { padding: "var(--s2) 0", caretColor: "var(--accent)" },
  ".cm-line": { padding: "0 var(--s3)" },
  ".cm-gutters": {
    backgroundColor: "transparent",
    color: "var(--text-3)",
    borderRight: "1px solid var(--border-subtle)",
    paddingLeft: "var(--s2)",
    paddingRight: "var(--s2)",
  },
  ".cm-activeLineGutter": { backgroundColor: "transparent", color: "var(--text)" },
  ".cm-activeLine": { backgroundColor: "var(--bg-hover)" },
  "&.cm-focused .cm-cursor": { borderLeftColor: "var(--accent)" },
  ".cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection": {
    backgroundColor: "var(--accent-soft)",
  },
  ".cm-matchingBracket, &.cm-focused .cm-matchingBracket": {
    backgroundColor: "var(--bg-active)",
    outline: "1px solid var(--border)",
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
      syntaxHighlighting(semanticHighlight),
      EditorView.editable.of(!props.readonly),
      EditorState.readOnly.of(!!props.readonly),
      theme,
      EditorView.updateListener.of((u) => {
        if (u.docChanged) emit("update:modelValue", u.state.doc.toString());
      }),
    ],
  });
});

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
  forced-color-adjust: none;
}
</style>
