import { reactive } from "vue";
import type { IconName } from "../components/ui/icons";

// Imperative feedback: toasts and dialogs rendered once by <FeedbackHost>, so
// any view can call toast() / confirm() / prompt() without threading a
// provider through the tree.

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

interface ConfirmRequest extends ConfirmOptions {
  id: number;
  cancelText?: string;
  resolve: (ok: boolean) => void;
}

export const toasts = reactive<Toast[]>([]);
export const dialogs = reactive<Array<ConfirmRequest | PromptRequest>>([]);

let seq = 0;

// Errors linger longer: they usually carry a message worth reading twice.
const DURATION: Record<ToastType, number> = { success: 2400, info: 3000, error: 5200 };

export function toast(message: string, type: ToastType = "success") {
  const id = ++seq;
  toasts.push({ id, type, message });
  window.setTimeout(() => dismissToast(id), DURATION[type]);
  return id;
}

export function dismissToast(id: number) {
  const i = toasts.findIndex((t) => t.id === id);
  if (i !== -1) toasts.splice(i, 1);
}

export function isConfirm(d: ConfirmRequest | PromptRequest): d is ConfirmRequest {
  return !("label" in d);
}

/** Ask yes/no. Resolves false when cancelled. */
export function confirm(opts: ConfirmOptions): Promise<boolean> {
  return new Promise((resolve) => {
    dialogs.push({ id: ++seq, cancelText: "取消", confirmText: "确认", ...opts, resolve });
  });
}

/** Ask for one value. Resolves null when cancelled. */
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

/** Confirm the dialog. Returns false (and leaves it open) on invalid input. */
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
