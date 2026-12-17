/// <reference types="vitest/config" />
import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import { writeFileSync, mkdirSync } from 'node:fs'
import { resolve } from 'node:path'

const outDir = resolve(import.meta.dirname, '../core/internal/webui/static')

/** Re-create the .gitkeep that emptyOutDir wipes, so the embed dir stays tracked. */
function keepGitkeep(): Plugin {
  return {
    name: 'hourglass-gitkeep',
    apply: 'build',
    closeBundle() {
      mkdirSync(outDir, { recursive: true })
      writeFileSync(resolve(outDir, '.gitkeep'), '')
    },
  }
}

const engine = 'http://127.0.0.1:7468'

export default defineConfig({
  plugins: [vue(), keepGitkeep()],
  build: {
    outDir,
    emptyOutDir: true,
    reportCompressedSize: true,
    target: 'es2022',
  },
  server: {
    proxy: {
      '/api': engine,
      '/sync': engine,
    },
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.ts'],
  },
})
