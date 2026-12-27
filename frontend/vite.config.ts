import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (
            id.includes("node_modules/react/") ||
            id.includes("node_modules/react-dom/") ||
            id.includes("node_modules/react-router")
          ) {
            return "vendor-react";
          }
          if (id.includes("node_modules/lucide-react/")) {
            return "vendor-icons";
          }
        },
      },
    },
  },
  server: {
    proxy: {
      "/robots.txt": { target: "http://127.0.0.1:8080", changeOrigin: false },
      "/sitemap.xml": { target: "http://127.0.0.1:8080", changeOrigin: false },
      "/bigejia.json": { target: "http://127.0.0.1:8080", changeOrigin: false },
      "/api": { target: "http://127.0.0.1:8080", changeOrigin: false },
      "/uploads": { target: "http://127.0.0.1:8080", changeOrigin: false },
    },
  },
});
