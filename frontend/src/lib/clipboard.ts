import { toast } from "./feedback";

/**
 * Copy text to the system clipboard and notify the user.
 * Falls back to a hidden textarea + execCommand when navigator.clipboard is restricted.
 */
export async function copyText(text: string, label?: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "");
      ta.style.position = "fixed";
      ta.style.left = "-9999px";
      ta.style.top = "-9999px";
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand("copy");
      document.body.removeChild(ta);
      if (!ok) throw new Error("copy command failed");
    }
    toast(label ? `已复制 ${label}` : "已复制");
    return true;
  } catch {
    toast("复制失败", "error");
    return false;
  }
}
