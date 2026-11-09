/// <reference types="vitest/config" />
import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv, type Plugin } from "vite";

const root = fileURLToPath(new URL(".", import.meta.url));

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

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, root, "");
  const configuredApiOrigin = env.INQUIRY_API_ORIGIN ?? process.env.INQUIRY_API_ORIGIN ?? "";
  const apiProxyOrigin = configuredApiOrigin || "http://localhost:8080";
  const embedApiOrigin = mode === "development"
    ? configuredApiOrigin
    : (env.VITE_INQUIRY_API_ORIGIN ?? process.env.VITE_INQUIRY_API_ORIGIN ?? "");
  return {
    plugins: [react(), tailwindcss(), appShellFallback()],
    resolve: {
      alias: { "@": `${root}src` },
    },
    define: {
      "import.meta.env.VITE_SUPABASE_URL": JSON.stringify(env.VITE_SUPABASE_URL ?? env.SUPABASE_URL ?? ""),
      "import.meta.env.VITE_SUPABASE_ANON_KEY": JSON.stringify(env.VITE_SUPABASE_ANON_KEY ?? env.SUPABASE_ANON_KEY ?? ""),
      "import.meta.env.VITE_INQUIRY_API_ORIGIN": JSON.stringify(embedApiOrigin.replace(/\/$/, "")),
    },
    server: {
      proxy: {
        "/api": apiProxyOrigin,
        "/healthz": apiProxyOrigin,
      },
    },
    build: {
      rollupOptions: {
        input: {
          // The landing entry becomes the shared shell for static public-route HTML.
          landing: `${root}index.html`,
          app: `${root}app/index.html`,
        },
      },
    },
    test: {
      environment: "jsdom",
      setupFiles: ["src/test/setup.ts"],
      css: false,
      maxWorkers: 1,
    },
  };
});
