import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import wails from "@wailsio/runtime/plugins/vite";

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
    // Let the dev page talk to a running app started with AWSTOOL_HTTP_ADDR, so
    // the UI can be iterated with HMR against real bindings and real data.
    proxy: {
      "/wails/runtime": {
        target: process.env.AWSTOOL_HTTP_ORIGIN || "http://127.0.0.1:9345",
        changeOrigin: true,
      },
    },
  },
  plugins: [vue(), wails("./bindings")],
});
