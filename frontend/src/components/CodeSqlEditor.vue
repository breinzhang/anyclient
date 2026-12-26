<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { EditorView, keymap, placeholder as cmPlaceholder } from "@codemirror/view";
import { Compartment, EditorState, Prec } from "@codemirror/state";
import { basicSetup } from "codemirror";
import { MySQL, sql } from "@codemirror/lang-sql";
import { indentWithTab } from "@codemirror/commands";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { tags } from "@lezer/highlight";
import { extractStatementAtOffset } from "../lib/sqlTools";

const props = defineProps<{
  modelValue: string;
  schema?: Record<string, string[]>;
  defaultTable?: string;
  placeholder?: string;
  readonly?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:modelValue", v: string): void;
  (e: "run"): void;
  (e: "run-all"): void;
}>();

const host = ref<HTMLDivElement | null>(null);
let view: EditorView | null = null;
const sqlCompartment = new Compartment();

const sqlHighlight = HighlightStyle.define([
  { tag: tags.keyword, color: "var(--accent)", fontWeight: "600" },
  { tag: [tags.typeName, tags.standard(tags.name)], color: "var(--badge-hash-fg)" },
  { tag: tags.string, color: "var(--success)" },
  { tag: tags.number, color: "var(--warning)" },
  { tag: [tags.bool, tags.null], color: "var(--badge-hash-fg)", fontWeight: "600" },
  { tag: tags.comment, color: "var(--text-3)", fontStyle: "italic" },
  { tag: [tags.operator, tags.punctuation, tags.bracket], color: "var(--text-2)" },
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
  "&.cm-focused": { outline: "none" },
  "&.cm-focused .cm-cursor": { borderLeftColor: "var(--accent)" },
  ".cm-selectionBackground, &.cm-focused .cm-selectionBackground, ::selection": {
    backgroundColor: "var(--accent-soft)",
  },
  ".cm-tooltip": {
    backgroundColor: "var(--bg-elevated)",
    border: "1px solid var(--border-subtle)",
    borderRadius: "var(--r-md)",
    boxShadow: "var(--shadow-float)",
    color: "var(--text)",
  },
  ".cm-tooltip-autocomplete > ul > li[aria-selected]": {
    backgroundColor: "var(--accent-soft)",
    color: "var(--text)",
  },
});

function buildSqlExtension() {
  return sql({
    dialect: MySQL,
    schema: props.schema,
    defaultTable: props.defaultTable || undefined,
    upperCaseKeywords: true,
  });
}

function getSelectedOrCurrentStatement(): string {
  if (!view) return props.modelValue.trim();
  const sel = view.state.selection.main;
  if (!sel.empty) {
    return view.state.sliceDoc(sel.from, sel.to).trim();
  }
  return extractStatementAtOffset(view.state.doc.toString(), sel.head);
}

function getAllText(): string {
  return view ? view.state.doc.toString() : props.modelValue;
}

function focus() {
  view?.focus();
}

defineExpose({ getSelectedOrCurrentStatement, getAllText, focus });

onMounted(() => {
  view = new EditorView({
    parent: host.value!,
    doc: props.modelValue,
    extensions: [
      basicSetup,
      Prec.highest(
        keymap.of([
          {
            key: "Mod-Enter",
            run: () => {
              emit("run");
              return true;
            },
          },
          {
            key: "Mod-Shift-Enter",
            run: () => {
              emit("run-all");
              return true;
            },
          },
        ])
      ),
      keymap.of([indentWithTab]),
      sqlCompartment.of(buildSqlExtension()),
      syntaxHighlighting(sqlHighlight),
      EditorView.editable.of(!props.readonly),
      EditorState.readOnly.of(!!props.readonly),
      cmPlaceholder(props.placeholder ?? "输入 SQL 语句：⌘Enter 执行当前语句，⇧⌘Enter 执行全部"),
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

watch(
  () => [props.schema, props.defaultTable],
  () => {
    if (view) {
      view.dispatch({ effects: sqlCompartment.reconfigure(buildSqlExtension()) });
    }
  },
  { deep: true }
);

onBeforeUnmount(() => view?.destroy());
</script>

<template>
  <div ref="host" class="cm-sql-host" />
</template>

<style scoped>
.cm-sql-host {
  height: 100%;
  overflow: hidden;
  forced-color-adjust: none;
}
</style>
