import fs from 'node:fs';
import path from 'node:path';
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

function resolveAppVersion(): string {
  if (process.env.APP_VERSION?.trim()) {
    return process.env.APP_VERSION.trim().replace(/^v/, '');
  }
  try {
    const versionFile = path.resolve(__dirname, '../VERSION');
    if (fs.existsSync(versionFile)) {
      const raw = fs.readFileSync(versionFile, 'utf-8').trim();
      if (raw) return raw.replace(/^v/, '');
    }
  } catch {
    // fallback to package.json
  }
  try {
    const pkg = JSON.parse(fs.readFileSync(path.resolve(__dirname, 'package.json'), 'utf-8')) as {
      version?: string;
    };
    if (pkg.version) return pkg.version;
  } catch {
    // ignore
  }
  return '1.0.0';
}

export default defineConfig({
  plugins: [react()],
  base: './',
  define: {
    __APP_VERSION__: JSON.stringify(resolveAppVersion()),
  },
  server: {
    port: 5173,
    strictPort: true,
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
});
