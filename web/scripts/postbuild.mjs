// Ensures web/dist/.gitkeep survives Vite's emptyOutDir so the backend's
// go:embed directive always has a directory to embed, even on a clean build.
import { mkdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const distDir = path.resolve(__dirname, '../dist')
mkdirSync(distDir, { recursive: true })
writeFileSync(path.join(distDir, '.gitkeep'), '')
console.log('postbuild: wrote dist/.gitkeep')
