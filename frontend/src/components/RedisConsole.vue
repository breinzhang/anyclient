<script setup lang="ts">
import { computed, nextTick, ref, useId, watch } from "vue";
import AppButton from "./ui/AppButton.vue";
import AppIconButton from "./ui/AppIconButton.vue";
import AppIcon from "./ui/AppIcon.vue";
import { copyText } from "../lib/clipboard";
import { errMsg } from "../lib/state";
import { completeCommandPrefix, findCommandSpec, QUICK_COMMANDS } from "../lib/redisCommands";
import * as Redis from "../../bindings/github.com/brein/awstool/internal/redissvc/service";
import type { CommandResult } from "../../bindings/github.com/brein/awstool/internal/redissvc/models";

interface ConsoleEntry {
  id: number;
  command: string;
  kind: string;
  output: string;
  rawJson?: string;
  elapsedMs: number;
  isError: boolean;
  mutated: boolean;
  ranAt: string;
  viewMode: "text" | "json";
  expanded: boolean;
}

const COLLAPSE_LINE_LIMIT = 24;
const HISTORY_LIMIT = 100;

const props = defineProps<{
  connName: string;
  endpointLabel?: string;
  visible?: boolean;
}>();

const emit = defineEmits<{
  (e: "mutated"): void;
  (e: "update:count", count: number): void;
}>();

const inputId = useId();
const feedRef = ref<HTMLElement | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);

const commandText = ref("");
const running = ref(false);
const inputError = ref("");
const entriesByConn = ref<Record<string, ConsoleEntry[]>>({});
const historyIndex = ref(-1);
const draftBeforeHistory = ref("");

let entrySeq = 0;

function historyStorageKey(conn: string) {
  return `anyclient.redis.cmdHistory.${conn}`;
}

function loadHistory(conn: string): string[] {
  if (!conn) return [];
  try {
    const raw = localStorage.getItem(historyStorageKey(conn));
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

function saveHistory(conn: string, list: string[]) {
  if (!conn) return;
  try {
    localStorage.setItem(historyStorageKey(conn), JSON.stringify(list.slice(-HISTORY_LIMIT)));
  } catch {
    // Ignore storage quota errors.
  }
}

const cmdHistory = ref<string[]>(loadHistory(props.connName));

const entries = computed<ConsoleEntry[]>(() => entriesByConn.value[props.connName] ?? []);

watch(
  () => entries.value.length,
  (n) => {
    emit("update:count", n);
  },
  { immediate: true }
);

watch(
  () => props.connName,
  (next) => {
    cmdHistory.value = loadHistory(next);
    historyIndex.value = -1;
    draftBeforeHistory.value = "";
    inputError.value = "";
    emit("update:count", entries.value.length);
  }
);

watch(
  () => props.visible,
  async (v) => {
    if (v) {
      await nextTick();
      inputRef.value?.focus();
    }
  }
);

const activeSpec = computed(() => findCommandSpec(commandText.value));

function formatClock(d: Date): string {
  return d.toTimeString().slice(0, 8);
}

function kindLabel(kind: string): string {
  switch (kind) {
    case "status":
      return "ok";
    case "integer":
      return "int";
    default:
      return kind;
  }
}

function displayedOutput(entry: ConsoleEntry): { text: string; totalLines: number; truncated: boolean } {
  const source = entry.viewMode === "json" && entry.rawJson ? entry.rawJson : entry.output;
  const lines = source.split("\n");
  if (entry.expanded || lines.length <= COLLAPSE_LINE_LIMIT) {
    return { text: source, totalLines: lines.length, truncated: false };
  }
  return {
    text: lines.slice(0, COLLAPSE_LINE_LIMIT).join("\n"),
    totalLines: lines.length,
    truncated: true,
  };
}

function pushEntry(res: CommandResult) {
  const conn = props.connName;
  if (!conn) return;
  const list = entriesByConn.value[conn] ?? [];
  const next: ConsoleEntry = {
    id: ++entrySeq,
    command: res.command,
    kind: res.kind,
    output: res.output,
    rawJson: res.rawJson || undefined,
    elapsedMs: res.elapsedMs,
    isError: res.isError,
    mutated: res.mutated,
    ranAt: formatClock(new Date()),
    viewMode: "text",
    expanded: false,
  };
  entriesByConn.value = {
    ...entriesByConn.value,
    [conn]: [...list, next],
  };
}

async function scrollFeedToBottom() {
  await nextTick();
  const el = feedRef.value;
  if (el) el.scrollTop = el.scrollHeight;
}

async function execute(cmdRaw?: string) {
  const conn = props.connName;
  const cmd = (cmdRaw ?? commandText.value).trim();
  if (!conn || running.value) return;
  if (!cmd) {
    inputError.value = "请输入要执行的 Redis 命令";
    inputRef.value?.focus();
    return;
  }
  inputError.value = "";
  running.value = true;
  try {
    const res = await Redis.ExecCommand(conn, cmd);
    if (conn !== props.connName) return;
    pushEntry(res);
    const prev = cmdHistory.value;
    if (prev[prev.length - 1] !== cmd) {
      const nextHist = [...prev, cmd].slice(-HISTORY_LIMIT);
      cmdHistory.value = nextHist;
      saveHistory(conn, nextHist);
    }
    historyIndex.value = -1;
    draftBeforeHistory.value = "";
    if (!cmdRaw) commandText.value = "";
    await scrollFeedToBottom();
    if (res.mutated && !res.isError) {
      emit("mutated");
    }
  } catch (e) {
    const msg = errMsg(e);
    pushEntry({
      command: cmd,
      kind: "error",
      output: msg,
      elapsedMs: 0,
      isError: true,
      mutated: false,
    });
    await scrollFeedToBottom();
  } finally {
    running.value = false;
    await nextTick();
    inputRef.value?.focus();
  }
}

function submitCommand() {
  void execute();
}

function fillCommand(cmd: string) {
  commandText.value = cmd;
  inputError.value = "";
  historyIndex.value = -1;
  inputRef.value?.focus();
}

function clearFeed() {
  const conn = props.connName;
  if (!conn) return;
  entriesByConn.value = {
    ...entriesByConn.value,
    [conn]: [],
  };
  inputRef.value?.focus();
}

function focusInput() {
  inputRef.value?.focus();
}

function onInputKeydown(e: KeyboardEvent) {
  if (e.key === "Enter") {
    if (e.isComposing || e.keyCode === 229) {
      e.preventDefault();
      return;
    }
    e.preventDefault();
    submitCommand();
    return;
  }

  if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "l") {
    e.preventDefault();
    clearFeed();
    return;
  }

  if (e.key === "Escape") {
    if (commandText.value) {
      e.preventDefault();
      commandText.value = "";
      historyIndex.value = -1;
      inputError.value = "";
    }
    return;
  }

  if (e.key === "Tab") {
    const completed = completeCommandPrefix(commandText.value);
    if (completed) {
      e.preventDefault();
      commandText.value = completed;
      inputError.value = "";
    }
    return;
  }

  if (e.key === "ArrowUp") {
    const hist = cmdHistory.value;
    if (hist.length === 0) return;
    e.preventDefault();
    if (historyIndex.value === -1) {
      draftBeforeHistory.value = commandText.value;
      historyIndex.value = hist.length - 1;
    } else if (historyIndex.value > 0) {
      historyIndex.value -= 1;
    }
    commandText.value = hist[historyIndex.value] ?? "";
    inputError.value = "";
    return;
  }

  if (e.key === "ArrowDown") {
    if (historyIndex.value === -1) return;
    e.preventDefault();
    const hist = cmdHistory.value;
    if (historyIndex.value < hist.length - 1) {
      historyIndex.value += 1;
      commandText.value = hist[historyIndex.value] ?? "";
    } else {
      historyIndex.value = -1;
      commandText.value = draftBeforeHistory.value;
    }
    inputError.value = "";
  }
}

defineExpose({ clearFeed, focusInput });
</script>

<template>
  <section class="console" aria-label="Redis 命令控制台">
    <div ref="feedRef" class="console__feed">
      <div v-if="entries.length === 0" class="console__empty">
        <div class="console__empty-inner">
          <h2 class="console__empty-title">Redis 命令控制台</h2>
          <p class="console__empty-desc">
            输入任意 Redis 命令并在当前连接上直接执行，支持引号参数、历史回溯与结构化 JSON 视图。
          </p>
          <div class="console__quick" role="group" aria-label="常用命令示例">
            <button
              v-for="q in QUICK_COMMANDS"
              :key="q.command"
              type="button"
              class="quick-cmd"
              :disabled="running"
              @click="execute(q.command)"
            >
              <span class="quick-cmd__code mono">{{ q.command }}</span>
              <span class="quick-cmd__desc">{{ q.description }}</span>
            </button>
          </div>
        </div>
      </div>

      <ol v-else class="console__list">
        <li v-for="entry in entries" :key="entry.id" class="cmd-entry reveal-host">
          <div class="cmd-entry__head">
            <span class="cmd-entry__prompt mono" aria-hidden="true">&gt;</span>
            <code class="cmd-entry__cmd mono">{{ entry.command }}</code>
            <span class="cmd-entry__meta">
              <span class="cmd-entry__kind mono" :class="{ 'is-error': entry.isError, 'is-nil': entry.kind === 'nil' }">
                {{ kindLabel(entry.kind) }}
              </span>
              <span class="cmd-entry__stat">{{ entry.elapsedMs }} ms</span>
              <span class="cmd-entry__stat">{{ entry.ranAt }}</span>
            </span>
            <span class="cmd-entry__actions row-action">
              <button
                v-if="entry.rawJson"
                type="button"
                class="entry-text-btn"
                @click="entry.viewMode = entry.viewMode === 'json' ? 'text' : 'json'"
              >
                {{ entry.viewMode === "json" ? "原始文本" : "JSON" }}
              </button>
              <AppIconButton icon="pen" label="填入输入框" size="sm" @click="fillCommand(entry.command)" />
              <AppIconButton icon="play" label="重新执行" size="sm" :disabled="running" @click="execute(entry.command)" />
              <AppIconButton
                icon="copy"
                label="复制结果"
                size="sm"
                @click="copyText(entry.viewMode === 'json' && entry.rawJson ? entry.rawJson : entry.output, '命令结果')"
              />
            </span>
          </div>

          <div
            class="cmd-entry__body"
            :class="{
              'is-error': entry.isError,
              'is-status': entry.kind === 'status',
              'is-nil': entry.kind === 'nil',
            }"
          >
            <pre class="cmd-entry__output mono">{{ displayedOutput(entry).text }}</pre>
            <button
              v-if="displayedOutput(entry).totalLines > COLLAPSE_LINE_LIMIT"
              type="button"
              class="cmd-entry__toggle"
              @click="entry.expanded = !entry.expanded"
            >
              {{
                entry.expanded
                  ? "收起输出"
                  : `展开全部 (共 ${displayedOutput(entry).totalLines} 行)`
              }}
            </button>
          </div>
        </li>
      </ol>
    </div>

    <div class="console__composer">
      <form class="console__form" novalidate @submit.prevent="submitCommand">
        <label :for="inputId" class="visually-hidden">Redis 命令</label>
        <div class="composer-box" :class="{ 'has-error': !!inputError }">
          <span class="composer-box__prompt mono" aria-hidden="true">&gt;</span>
          <input
            :id="inputId"
            ref="inputRef"
            v-model="commandText"
            type="text"
            class="composer-box__input mono"
            placeholder="输入命令，如 GET user:1 或 HGETALL session:42"
            autocomplete="off"
            autocorrect="off"
            autocapitalize="none"
            spellcheck="false"
            enterkeyhint="send"
            :disabled="running"
            :aria-invalid="inputError ? 'true' : 'false'"
            :aria-describedby="inputError ? `${inputId}-err` : `${inputId}-hint`"
            @input="inputError = ''"
            @keydown="onInputKeydown"
          />
          <AppButton type="submit" variant="primary" size="sm" icon="play" :loading="running">执行</AppButton>
        </div>

        <div class="console__foot">
          <span v-if="inputError" :id="`${inputId}-err`" class="console__error" role="alert">
            {{ inputError }}
          </span>
          <span v-else-if="activeSpec" :id="`${inputId}-hint`" class="console__syntax mono">
            {{ activeSpec.signature }}
            <span class="console__syntax-desc">{{ activeSpec.summary }}</span>
          </span>
          <span v-else :id="`${inputId}-hint`" class="console__hint">
            {{ endpointLabel ? `已连接 ${endpointLabel}` : "支持双引号/单引号参数与 RESP3 结果格式化" }}
          </span>
          <span class="console__keys">Enter 执行 · ↑↓ 历史 · Tab 补全 · ⌘L 清空</span>
        </div>
      </form>
    </div>
  </section>
</template>

<style scoped>
.console {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
  min-width: 0;
}

.console__feed {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding-inline-end: 2px;
}

.console__empty {
  display: flex;
  align-items: center;
  min-height: 100%;
  padding: var(--s6) var(--s2);
}

.console__empty-inner {
  display: flex;
  flex-direction: column;
  gap: var(--s3);
  max-width: 560px;
}

.console__empty-title {
  font: var(--text-title);
  color: var(--text);
}

.console__empty-desc {
  font-size: var(--fs-sm);
  line-height: 1.55;
  color: var(--text-2);
}

.console__quick {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: var(--s2);
  margin-top: var(--s2);
}

.quick-cmd {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--s3);
  min-block-size: var(--control-h-lg);
  padding: var(--s2) var(--s3);
  border-radius: var(--r-md);
  border: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
  text-align: left;
  transition:
    border-color var(--dur-fast) var(--ease),
    background-color var(--dur-fast) var(--ease);
}

.quick-cmd:hover:not(:disabled) {
  border-color: var(--border-control);
  background: var(--bg-hover);
}

.quick-cmd__code {
  font-size: var(--fs-xs);
  font-weight: 600;
  color: var(--text);
}

.quick-cmd__desc {
  font-size: var(--fs-xs);
  color: var(--text-3);
  white-space: nowrap;
}

.console__list {
  display: flex;
  flex-direction: column;
}

.cmd-entry {
  display: flex;
  flex-direction: column;
  gap: var(--s2);
  padding: var(--s3) 0;
  border-block-end: 1px solid var(--border-subtle);
}

.cmd-entry:last-child {
  border-block-end: 0;
}

.cmd-entry__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s2);
  min-width: 0;
}

.cmd-entry__prompt {
  color: var(--accent);
  font-weight: 600;
  font-size: var(--fs-sm);
  flex: none;
  user-select: none;
}

.cmd-entry__cmd {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-sm);
  font-weight: 600;
  color: var(--text);
  overflow-wrap: anywhere;
  user-select: text;
}

.cmd-entry__meta {
  display: inline-flex;
  align-items: center;
  gap: var(--s3);
  flex: none;
  font-size: var(--fs-xs);
  font-variant-numeric: tabular-nums;
  color: var(--text-3);
}

.cmd-entry__kind {
  color: var(--text-2);
}

.cmd-entry__kind.is-error {
  color: var(--danger);
}

.cmd-entry__kind.is-nil {
  color: var(--text-3);
}

.cmd-entry__actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex: none;
}

.entry-text-btn {
  min-block-size: 24px;
  padding: 0 var(--s2);
  border-radius: var(--r-xs);
  font-size: var(--fs-xs);
  font-weight: 500;
  color: var(--text-2);
  transition:
    background-color var(--dur-fast) var(--ease),
    color var(--dur-fast) var(--ease);
}

.entry-text-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}

.cmd-entry__body {
  margin-inline-start: var(--s2);
  padding-inline-start: var(--s3);
  border-inline-start: 2px solid var(--border);
}

.cmd-entry__body.is-status {
  border-inline-start-color: var(--success);
}

.cmd-entry__body.is-nil {
  border-inline-start-color: var(--border-subtle);
}

.cmd-entry__body.is-error {
  border-inline-start-color: var(--danger);
}

.cmd-entry__output {
  margin: 0;
  font-size: var(--fs-sm);
  line-height: 1.55;
  color: var(--text);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}

.cmd-entry__body.is-error .cmd-entry__output {
  color: var(--danger);
}

.cmd-entry__body.is-nil .cmd-entry__output {
  color: var(--text-3);
}

.cmd-entry__toggle {
  margin-top: var(--s2);
  font-size: var(--fs-xs);
  font-weight: 500;
  color: var(--accent);
}

.cmd-entry__toggle:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.console__composer {
  flex: none;
  padding-top: var(--s3);
  border-block-start: 1px solid var(--border-subtle);
  background: var(--bg);
}

.console__form {
  display: flex;
  flex-direction: column;
  gap: var(--s2);
}

.composer-box {
  display: flex;
  align-items: center;
  gap: var(--s2);
  min-block-size: var(--control-h-lg);
  padding: 3px 4px 3px var(--s3);
  border-radius: var(--r-md);
  border: 1px solid var(--border-control);
  background: var(--bg-field);
  transition:
    border-color var(--dur-fast) var(--ease),
    box-shadow var(--dur-fast) var(--ease);
}

.composer-box:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.composer-box.has-error {
  border-color: var(--danger);
}

.composer-box__prompt {
  color: var(--accent);
  font-weight: 600;
  font-size: var(--fs-md);
  flex: none;
  user-select: none;
}

.composer-box__input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: var(--text);
  font-size: var(--fs-sm);
  line-height: 1.4;
}

.composer-box__input:focus {
  outline: none;
}

.console__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--s2);
  font-size: var(--fs-xs);
  color: var(--text-3);
}

.console__syntax {
  color: var(--text-2);
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s2);
}

.console__syntax-desc {
  font-family: var(--font-sans);
  color: var(--text-3);
}

.console__error {
  color: var(--danger);
  font-weight: 500;
}

.console__keys {
  margin-inline-start: auto;
  white-space: nowrap;
}
</style>
