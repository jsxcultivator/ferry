import { describe, expect, it } from 'vitest'
import { detectLanguage } from './language'

function id(path: string) {
  return detectLanguage(path).id
}
function label(path: string) {
  return detectLanguage(path).label
}

describe('detectLanguage', () => {
  it('detects common extensions', () => {
    expect(id('app.ts')).toBe('typescript')
    expect(id('index.js')).toBe('javascript')
    expect(id('style.css')).toBe('css')
    expect(id('readme.md')).toBe('markdown')
    expect(id('main.go')).toBe('go')
    expect(id('lib.rs')).toBe('rust')
    expect(id('script.py')).toBe('python')
    expect(id('query.sql')).toBe('sql')
    expect(id('config.yaml')).toBe('yaml')
    expect(id('run.sh')).toBe('shell')
    expect(id('index.html')).toBe('html')
    expect(id('app.json')).toBe('json')
    expect(id('styles.scss')).toBe('scss')
    expect(id('App.java')).toBe('java')
    expect(id('index.php')).toBe('php')
  })

  it('labels JSX/TSX as TypeScript JSX while keeping the right Monaco id', () => {
    expect(detectLanguage('component.tsx')).toEqual({ id: 'typescript', label: 'TypeScript JSX' })
    expect(detectLanguage('component.jsx')).toEqual({ id: 'javascript', label: 'TypeScript JSX' })
  })

  it('registers a Monarch tokenizer for TOML since Monaco has none built in', () => {
    expect(detectLanguage('Cargo.toml')).toEqual({ id: 'ferry-toml', label: 'TOML' })
  })

  it('detects dotfiles and special names without extensions', () => {
    expect(id('Dockerfile')).toBe('dockerfile')
    expect(id('dockerfile')).toBe('dockerfile')
    expect(id('Dockerfile.prod')).toBe('dockerfile')
    expect(id('Makefile')).toBe('ferry-makefile')
    expect(id('.bashrc')).toBe('shell')
    expect(id('.zshrc')).toBe('shell')
    expect(id('.profile')).toBe('shell')
    expect(id('.env')).toBe('ferry-dotenv')
    expect(id('.env.local')).toBe('ferry-dotenv')
    expect(id('.env.production')).toBe('ferry-dotenv')
    expect(id('nginx.conf')).toBe('ferry-nginx')
  })

  it('detects nginx configs by directory context, not just filename', () => {
    expect(id('/etc/nginx/nginx.conf')).toBe('ferry-nginx')
    expect(id('/etc/nginx/conf.d/app.conf')).toBe('ferry-nginx')
    expect(id('/etc/nginx/sites-available/default')).toBe('ferry-nginx')
    expect(id('/etc/nginx/sites-enabled/myapp')).toBe('ferry-nginx')
  })

  it('does not misdetect an unrelated .conf file as nginx', () => {
    expect(id('/etc/app/custom.conf')).toBe('plaintext')
  })

  it('detects Caddyfile and Jenkinsfile with their own tokenizers', () => {
    expect(detectLanguage('Caddyfile')).toEqual({ id: 'ferry-caddyfile', label: 'Caddyfile' })
    expect(detectLanguage('Jenkinsfile')).toEqual({ id: 'ferry-groovy', label: 'Jenkinsfile (Groovy)' })
  })

  it('detects docker-compose.yml as YAML', () => {
    expect(id('docker-compose.yml')).toBe('yaml')
    expect(id('docker-compose.yaml')).toBe('yaml')
  })

  it('detects systemd unit files and generic .ini as Ini', () => {
    expect(id('app.service')).toBe('ini')
    expect(id('settings.ini')).toBe('ini')
  })

  it('falls back to plaintext for unknown extensions', () => {
    expect(id('notes.xyz')).toBe('plaintext')
    expect(id('noextension')).toBe('plaintext')
  })

  it('uses only the basename of a full path', () => {
    expect(id('/srv/www/app/index.tsx')).toBe('typescript')
    expect(label('/srv/www/app/index.tsx')).toBe('TypeScript JSX')
  })
})
