import vue from "@vitejs/plugin-vue";
import { fileURLToPath } from "node:url";
import { viteSingleFile } from "vite-plugin-singlefile";
import { defineConfig } from "vitest/config";

const at = (path: string) => fileURLToPath(new URL(path, import.meta.url));

/** The app of each folder in panel, beside the page Forms. */
const MODES: Record<string, string> = { request: "ctoup_forms_request", meeting: "ctoup_forms_meeting" };

// One HTML file for each app: Office's frame loads nothing from an address.
export default defineConfig(({ mode }) => ({
  root: at(mode === "test" ? "." : `panel${MODES[mode] ? `/${mode}` : ""}`),
  base: "./",
  plugins: [
    vue({
      template: {
        compilerOptions: { isCustomElement: (tag) => tag.startsWith("office-") },
      },
    }),
    ...(mode === "test" ? [] : [viteSingleFile({ removeViteModuleLoader: true })]),
  ],
  build: {
    outDir: at(`apps/${MODES[mode] ?? "ctoup_forms_page"}`),
    // manifest.json is there too.
    emptyOutDir: false,
    assetsInlineLimit: 100_000_000,
    cssCodeSplit: false,
    reportCompressedSize: false,
  },
  test: { environment: "happy-dom", include: ["test/*.spec.ts"] },
}));
