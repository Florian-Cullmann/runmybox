import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  root: 'ui',
  plugins: [
    react(),
    {
      name: 'browser-embedding-test',
      configureServer(server) {
        // Only the controlled development page refuses framing.
        server.middlewares.use('/src/apps/browser/examples/standalone.html', (_request, response, next) => {
          response.setHeader('Content-Security-Policy', "frame-ancestors 'none'")
          next()
        })
      },
    },
  ],
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    open: false,
  },
})
