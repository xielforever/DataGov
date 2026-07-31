import path from "path";
import { fileURLToPath } from "url";
import fs from "node:fs";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";
import { mockApiPlugin } from "./src/mock/plugin";

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  const backendTarget = env.VITE_BACKEND_TARGET || "http://127.0.0.1:8080";

  // 自签 HTTPS 仅在 dev 下启用，证书在 .cert/（gitignored）。
  const certKey = path.resolve(__dirname, ".cert/key.pem");
  const certFile = path.resolve(__dirname, ".cert/cert.pem");
  const devHttps =
    mode !== "production" && fs.existsSync(certKey) && fs.existsSync(certFile)
      ? { key: fs.readFileSync(certKey), cert: fs.readFileSync(certFile) }
      : undefined;

  return {
    plugins:
      mode !== "production"
        ? [mockApiPlugin(), react(), tailwindcss(), viteSingleFile()]
        : [react(), tailwindcss(), viteSingleFile()],
    resolve: {
      alias: {
        "@": path.resolve(__dirname, "src"),
      },
    },
    server: {
      // host is set via the CLI --host flag (scripts/dev-up.sh uses 0.0.0.0 so the
      // dev server is reachable via the machine's LAN IP, not just 127.0.0.1).
      // allowedHosts lets browsers reach vite via that external IP/hostname
      // without vite's default Host check returning 403.
      allowedHosts: true,
      https: devHttps,
      proxy: {
        "/api/v1/auth": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/health": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/metadata": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/filter-options": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/dashboard": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/service": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/ops": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/assets": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/business-domains": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/development": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/ai": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/approvals": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/iam": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/system": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/home": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/quality": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/security": {
          target: backendTarget,
          changeOrigin: true,
        },
        "/api/v1/standard": {
          target: backendTarget,
          changeOrigin: true,
        },
      },
    },
  };
});
