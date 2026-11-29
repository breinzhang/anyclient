import { reactive } from "vue";
import type { IconName } from "../components/ui/icons";

export type ToastType = "success" | "error" | "info";

export interface Toast {
  id: number;
  type: ToastType;
  message: string;
}

export interface ConfirmOptions {
  title: string;
  message?: string;
  confirmText?: string;
  cancelText?: string;
  icon?: IconName;
  destructive?: boolean;
}

export interface PromptOptions {
  title: string;
  label: string;
  value?: string;
  placeholder?: string;
  cancelText?: string;
  confirmText?: string;
  /** "number" only accepts whole seconds. */
  kind?: "text" | "number";
  mono?: boolean;
}

export interface PromptRequest extends PromptOptions {
  id: number;
  resolve: (v: string | null) => void;
}

export interface ConfirmRequest extends ConfirmOptions {
  id: number;
  cancelText?: string;
  destructive: boolean;
  resolve: (ok: boolean) => void;
}

export const toasts = reactive<Toast[]>([]);
export const dialogs = reactive<Array<ConfirmRequest | PromptRequest>>([]);

let seq = 0;

const DURATION: Record<ToastType, number> = { success: 2800, info: 3200, error: 5500 };
const timers = new Map<number, { timer: number; type: ToastType; startedAt: number; remaining: number }>();

function scheduleDismiss(id: number, delay: number, type: ToastType) {
  const existing = timers.get(id);
  if (existing) window.clearTimeout(existing.timer);
  const timer = window.setTimeout(() => dismissToast(id), delay);
  timers.set(id, { timer, type, startedAt: Date.now(), remaining: delay });
}

export function toast(message: string, type: ToastType = "success") {
  const id = ++seq;
  toasts.push({ id, type, message });
  scheduleDismiss(id, DURATION[type], type);
  return id;
}

export function pauseToast(id: number) {
  const entry = timers.get(id);
  if (!entry) return;
  window.clearTimeout(entry.timer);
  entry.remaining = Math.max(400, entry.remaining - (Date.now() - entry.startedAt));
}

export function resumeToast(id: number) {
  const entry = timers.get(id);
  if (!entry) return;
  scheduleDismiss(id, entry.remaining, entry.type);
}

export function dismissToast(id: number) {
  const entry = timers.get(id);
  if (entry) {
    window.clearTimeout(entry.timer);
    timers.delete(id);
  }
  const i = toasts.findIndex((t) => t.id === id);
  if (i !== -1) toasts.splice(i, 1);
}

export function isConfirm(d: ConfirmRequest | PromptRequest): d is ConfirmRequest {
  return !("label" in d);
}

export function confirm(opts: ConfirmOptions): Promise<boolean> {
  const destructive = opts.destructive ?? /删除|移除|清空/.test(opts.confirmText ?? opts.title);
  return new Promise((resolve) => {
    dialogs.push({ id: ++seq, cancelText: "取消", confirmText: "确认", destructive, ...opts, resolve });
  });
}

export function prompt(opts: PromptOptions): Promise<string | null> {
  return new Promise((resolve) => {
    dialogs.push({ id: ++seq, confirmText: "确认", ...opts, resolve });
  });
}

function settle(id: number, value: boolean | string | null) {
  const i = dialogs.findIndex((d) => d.id === id);
  if (i === -1) return;
  const [d] = dialogs.splice(i, 1);
  if (isConfirm(d)) d.resolve(value === true);
  else d.resolve(typeof value === "string" ? value : null);
}

export function acceptDialog(d: ConfirmRequest | PromptRequest, value?: string) {
  if (!isConfirm(d) && d.kind === "number" && value && !/^\d+$/.test(value.trim())) {
    return false;
  }
  settle(d.id, value ?? true);
  return true;
}

export function cancelDialog(id: number) {
  settle(id, null);
}
