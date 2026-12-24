import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { defineConfig } from 'vite';
import type { Plugin } from 'vite';
import react from '@vitejs/plugin-react';

/** 构建清空 dist 后补回 .gitkeep，保证 Go embed 目录在仓库中始终存在 */
function preserveGitkeep(): Plugin {
  return {
    name: 'polaris-preserve-gitkeep',
    closeBundle() {
      const dir = resolve(process.cwd(), '../backend/internal/webui/dist');
      mkdirSync(dir, { recursive: true });
      const keep = resolve(dir, '.gitkeep');
      if (!existsSync(keep)) writeFileSync(keep, '');
    },
  };
}

export default defineConfig({
  plugins: [react(), preserveGitkeep()],
  base: '/',
  build: {
    outDir: '../backend/internal/webui/dist',
    emptyOutDir: true,
    target: 'es2020',
  },
  server: {
    port: 5173,
    proxy: {
      '/api': { target: 'http://localhost:8080', changeOrigin: true },
      '/go': { target: 'http://localhost:8080', changeOrigin: true },
      '/r': { target: 'http://localhost:8080', changeOrigin: true },
      '/blog': { target: 'http://localhost:8080', changeOrigin: true },
      '/t.js': { target: 'http://localhost:8080', changeOrigin: true },
    },
  },
});
