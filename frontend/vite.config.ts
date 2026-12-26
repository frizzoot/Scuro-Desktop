import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

export default defineConfig({
  // The packages carry this file, and so does the program itself.
  build: { assetsInlineLimit: 0, license: { fileName: 'licenses.md' } },
  plugins: [svelte()],
})
