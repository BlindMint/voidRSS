import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

export default defineConfig({
  plugins: [svelte()],
  build: {
    outDir: process.env.VOIDRSS_EMBED_DIR ?? 'build',
    emptyOutDir: true
  },
  server: {
    host: '0.0.0.0',
    proxy: {
      '/api': 'http://127.0.0.1:8080',
      '/background': 'http://127.0.0.1:8080'
    }
  }
});
