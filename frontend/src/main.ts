import { createApp } from "vue";
import App from "./App.vue";
import "./styles/fonts.css";
import "./styles/tokens.css";
import "./styles/base.css";
import "./styles/controls.css";
import "./styles/layout.css";
import "./lib/theme";

// Dev builds only: keep uncaught errors and console.error output on window so
// an automated browser pass can assert a clean console. Stripped from release.
if (import.meta.env.DEV) {
  const errors: string[] = [];
  (window as unknown as { __errors: string[] }).__errors = errors;
  window.addEventListener("error", (e) => errors.push(`error: ${e.message}`));
  window.addEventListener("unhandledrejection", (e) => errors.push(`rejection: ${String(e.reason)}`));
  const orig = console.error.bind(console);
  console.error = (...args: unknown[]) => {
    errors.push(`console.error: ${args.map(String).join(" ")}`);
    orig(...args);
  };
  const origWarn = console.warn.bind(console);
  console.warn = (...args: unknown[]) => {
    errors.push(`console.warn: ${args.map(String).join(" ")}`);
    origWarn(...args);
  };
}

createApp(App).mount("#app");
