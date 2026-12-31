import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 5173,
    proxy: {
      // The API only accepts its own page: keep the browser's Host, so it matches the Origin
      '/api': { target: 'http://localhost:3777', changeOrigin: false },
    },
  },
})
