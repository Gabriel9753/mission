import vue from '@vitejs/plugin-vue'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [vue(), {
    name: 'mission-offline-capture',
    apply: 'build',
    generateBundle(_, bundle) {
      const code = readFileSync(new URL('./capture-worker.js', import.meta.url), 'utf8')
      const icons = ['/assets/mission-192.png', '/assets/mission-512.png']
      const assets = ['/', ...icons, ...Object.keys(bundle).filter(name => name.startsWith('assets/')).sort().map(name => '/' + name)]
      const hash = createHash('sha256').update(code).update(JSON.stringify(assets))
      hash.update(readFileSync(new URL('./index.html', import.meta.url)))
      for (const icon of icons) hash.update(readFileSync(new URL('./public' + icon, import.meta.url)))
      this.emitFile({
        type: 'asset', fileName: 'sw.js',
        source: 'const cacheName = "mission-shell-' + hash.digest('hex').slice(0, 16) + '";\nconst shellFiles = ' + JSON.stringify(assets) + ';\n' + code,
      })
    },
  }],
  server: {
    port: 5173,
    strictPort: true,
    proxy: { '/api': 'http://localhost:8080', '/datenbank': 'http://localhost:8080' },
  },
})
