import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  base: '/moma/',
  plugins: [svelte()],
  server: {
    port: 5173,
    proxy: {
      '/moma/api': {
        target: 'http://127.0.0.1:18150',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
  },
});
