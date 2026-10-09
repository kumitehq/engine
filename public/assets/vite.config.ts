import { defineConfig } from "vite";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { readFileSync, writeFileSync } from "node:fs";

const simplifyKeys = () => {
  return {
    name: "simplifyKeys",
    apply: "build",

    closeBundle() {
      const file = join(import.meta.dirname, "dist/manifest.json");
      const manifest = JSON.parse(readFileSync(file, "utf8"));

      const simplified = Object.fromEntries(
        Object.entries(manifest).map(([key, value]) => [
          key.split("/").pop(),
          value,
        ]),
      );

      writeFileSync(file, JSON.stringify(simplified, null, 2));
    },
  };
}

export default defineConfig({
  plugins: [simplifyKeys()],
  resolve: {
    alias: {
      "~": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  build: {
    manifest: "manifest.json",
    outDir: join(import.meta.dirname, "dist"),
    assetsDir: "",
    emptyOutDir: true,
    cssCodeSplit: false,
    rolldownOptions: {
      input: { app: "src/main.ts" },
    },
  },
});
