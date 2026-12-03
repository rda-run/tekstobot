import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// Em desenvolvimento, tudo que não é interface vai para o servidor Go.
const go = "http://localhost:8080";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: { "/api": go, "/auth": go },
  },
  build: { chunkSizeWarningLimit: 2000 },
});
