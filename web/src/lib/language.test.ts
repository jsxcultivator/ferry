import { describe, expect, it } from 'vitest'
import { detectLanguage } from './language'

describe('detectLanguage', () => {
  it('detects common extensions', () => {
    expect(detectLanguage('app.ts')).toBe('typescript')
    expect(detectLanguage('component.tsx')).toBe('typescript')
    expect(detectLanguage('index.js')).toBe('javascript')
    expect(detectLanguage('style.css')).toBe('css')
    expect(detectLanguage('readme.md')).toBe('markdown')
    expect(detectLanguage('main.go')).toBe('go')
    expect(detectLanguage('lib.rs')).toBe('rust')
    expect(detectLanguage('script.py')).toBe('python')
    expect(detectLanguage('query.sql')).toBe('sql')
    expect(detectLanguage('config.yaml')).toBe('yaml')
    expect(detectLanguage('config.toml')).toBe('toml')
    expect(detectLanguage('run.sh')).toBe('shell')
  })
  it('detects dotfiles and special names without extensions', () => {
    expect(detectLanguage('Dockerfile')).toBe('dockerfile')
    expect(detectLanguage('.env')).toBe('ferry-dotenv')
    expect(detectLanguage('.env.production')).toBe('ferry-dotenv')
    expect(detectLanguage('nginx.conf')).toBe('ferry-nginx')
  })
  it('falls back to plaintext for unknown extensions', () => {
    expect(detectLanguage('notes.xyz')).toBe('plaintext')
    expect(detectLanguage('noextension')).toBe('plaintext')
  })
  it('uses only the basename of a full path', () => {
    expect(detectLanguage('/srv/www/app/index.tsx')).toBe('typescript')
  })
})
