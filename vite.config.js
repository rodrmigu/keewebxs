import fs from 'node:fs'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import vuetify from 'vite-plugin-vuetify'

const pkg = JSON.parse(fs.readFileSync(new URL('./package.json', import.meta.url), 'utf8'))
let fileVersion = ''
try {
  fileVersion = fs.readFileSync(new URL('./VERSION', import.meta.url), 'utf8').trim()
} catch {
  // fallback to package.json if VERSION is unavailable
}
const appVersion = process.env.APP_VERSION || fileVersion || pkg.version || '0.0.0'

export default defineConfig({
  define: {
    __APP_VERSION__: JSON.stringify(appVersion),
  },
  build: {
    target: ['es2019', 'chrome80', 'safari13.1'],
  },
  plugins: [
    vue(),
    vuetify({ autoImport: true }),
  ],
  server: {
    host: true,
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:3000',
        changeOrigin: true,
        configure(proxy) {
          proxy.on('error', (_err, _req, res) => {
            if (!res || res.headersSent) return
            const body = JSON.stringify({
              error: 'Cannot reach the KeeWebXS backend API on port 3000. Start it with "npm run dev:server".',
            })
            res.writeHead(502, {
              'Content-Type': 'application/json; charset=utf-8',
              'Content-Length': Buffer.byteLength(body),
            })
            res.end(body)
          })
        },
      },
    },
  },
})
