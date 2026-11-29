import { computed, ref, watch } from "vue";

// System-respecting two-state theme model:
// - "system" (no stored override): <meta name="color-scheme"> stays "light dark"
// - "light" / "dark": stored explicitly in localStorage when overriding system
export type Theme = "light" | "dark";
export type ThemePreference = "system" | Theme;

const STORAGE_KEY = "anyclient.theme";
const LEGACY_KEY = "localdevtool.theme";

const mql = typeof window !== "undefined" && window.matchMedia
  ? window.matchMedia("(prefers-color-scheme: dark)")
  : null;

const systemDark = ref(mql ? mql.matches : false);

if (mql) {
  const onMediaChange = (e: MediaQueryListEvent) => {
    systemDark.value = e.matches;
  };
  mql.addEventListener("change", onMediaChange);
}

function readStored(): ThemePreference {
  try {
    const saved = localStorage.getItem(STORAGE_KEY) ?? localStorage.getItem(LEGACY_KEY);
    if (saved === "light" || saved === "dark") return saved;
  } catch {
    // Ignore storage errors in restricted environments.
  }
  return "system";
}

export const themePreference = ref<ThemePreference>(readStored());

export const resolvedTheme = computed<Theme>(() => {
  if (themePreference.value === "light" || themePreference.value === "dark") {
    return themePreference.value;
  }
  return systemDark.value ? "dark" : "light";
});

// Backward-compatible alias returning the currently rendered theme.
export const theme = resolvedTheme;

export function setTheme(pref: ThemePreference) {
  themePreference.value = pref;
  try {
    if (pref === "system") {
      localStorage.removeItem(STORAGE_KEY);
      localStorage.removeItem(LEGACY_KEY);
    } else {
      localStorage.setItem(STORAGE_KEY, pref);
    }
  } catch {
    // Ignore storage errors.
  }
}

export function toggleTheme() {
  const target: Theme = resolvedTheme.value === "dark" ? "light" : "dark";
  const osTheme: Theme = systemDark.value ? "dark" : "light";
  // If target matches OS preference, revert to system ("light dark"); otherwise pin target.
  setTheme(target === osTheme ? "system" : target);
}

function applyTheme(pref: ThemePreference, rendered: Theme) {
  if (typeof document === "undefined") return;
  const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  if (meta) {
    meta.content = pref === "system" ? "light dark" : pref;
  }
  if (pref === "system") {
    delete document.documentElement.dataset.theme;
  } else {
    document.documentElement.dataset.theme = pref;
  }
  document.documentElement.classList.toggle("dark", rendered === "dark");
}

watch(
  [themePreference, resolvedTheme],
  ([pref, rendered]) => {
    applyTheme(pref, rendered);
  },
  { immediate: true }
);

if (typeof window !== "undefined") {
  window.addEventListener("storage", (e) => {
    if (e.key === STORAGE_KEY || e.key === LEGACY_KEY || e.key === null) {
      themePreference.value = readStored();
    }
  });
}
