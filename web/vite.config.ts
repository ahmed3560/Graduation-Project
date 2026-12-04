import { defineConfig, loadEnv } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig(({ mode }) => {
  // Reads web/.env, web/.env.local, etc. Only used by the dev server, never shipped to the browser.
  const env = loadEnv(mode, process.cwd(), 'VITE_');
  const proxyTarget = env.VITE_PROXY_TARGET || 'http://localhost:8080';

  return {
    plugins: [react()],
    server: {
      proxy: {
        // /api/healthz -> <target>/healthz, /api/v1/orders -> <target>/v1/orders.
        // Point VITE_PROXY_TARGET at http://localhost:4010 to use the Prism mock instead of the Go API.
        '/api': {
          target: proxyTarget,
          changeOrigin: true,
          rewrite: (path) => path.replace(/^\/api/, ''),
        },
      },
    },
  };
});
