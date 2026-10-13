/// <reference types="vitest/config" />
import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

const root = fileURLToPath(new URL(".", import.meta.url));
const apiOrigin = process.env.INQUIRY_API_ORIGIN ?? "http://localhost:8080";

// The application is a single-page app mounted at /app/. Deep links such as
// /app/<workspace>/inbox are client routes, so the dev and preview servers
// answer them with the application shell, as internal/web does in production.
function appShellFallback(): Plugin {
  const rewrite = (url: string | undefined): string | undefined => {
    if (!url) return url;
    const path = url.split("?")[0] ?? "";
    const isAppRoute = path === "/app" || (path.startsWith("/app/") && !path.slice("/app/".length).includes("."));
    return isAppRoute ? "/app/index.html" : url;
  };
  return {
    name: "inquiry-app-shell-fallback",
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        req.url = rewrite(req.url);
        next();
      });
    },
    configurePreviewServer(server) {
      server.middlewares.use((req, _res, next) => {
        req.url = rewrite(req.url);
        next();
      });
    },
  };
}

export default defineConfig({
  plugins: [react(), appShellFallback()],
  resolve: {
    alias: { "@": `${root}src` },
  },
  server: {
    proxy: {
      "/api": apiOrigin,
      "/healthz": apiOrigin,
    },
  },
  build: {
    rollupOptions: {
      input: {
        landing: `${root}index.html`,
        app: `${root}app/index.html`,
      },
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["src/test/setup.ts"],
    css: false,
  },
});
