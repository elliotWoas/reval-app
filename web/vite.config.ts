import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath, URL } from "node:url";

// The Go server serves dist/ in production. In development, /api is proxied to the Go API
// (the real bot with WEBAPP_ADDR, or `go run ./cmd/devserver`).
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  server: {
    host: true,
    port: 5173,
    proxy: { "/api": process.env.API_PROXY ?? "http://127.0.0.1:8081" },
  },
  build: { target: "es2020", sourcemap: false, chunkSizeWarningLimit: 600 },
  test: { environment: "node" },
});
