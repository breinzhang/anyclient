import { ref, watch } from "vue";

// Light/dark appearance, persisted. The design is specified in light values,
// so light is the default for a fresh install; the dark palette is the same
// neutrals inverted plus a lighter accent.
export type Theme = "light" | "dark";

const STORAGE_KEY = "anyclient.theme";

function initial(): Theme {
  const saved = localStorage.getItem(STORAGE_KEY) ?? localStorage.getItem("localdevtool.theme");
  return saved === "dark" ? "dark" : "light";
}

export const theme = ref<Theme>(initial());

export function setTheme(t: Theme) {
  theme.value = t;
}

export function toggleTheme() {
  theme.value = theme.value === "dark" ? "light" : "dark";
}

watch(
  theme,
  (t) => {
    document.documentElement.classList.toggle("dark", t === "dark");
    localStorage.setItem(STORAGE_KEY, t);
  },
  { immediate: true }
);
