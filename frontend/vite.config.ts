import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import wails from "@wailsio/runtime/plugins/vite";

// Tests need the reactivity of the browser, not of server-side rendering.
const test = !!process.env.VITEST;

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [svelte(test ? { dynamicCompileOptions: () => ({ generate: "client" }) } : {}), wails("./bindings")],
});
