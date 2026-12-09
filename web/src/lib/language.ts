// Filename/path -> Monaco language id + human display label, plus the set
// of extensions/names that need a custom Monarch tokenizer registered
// (nginx, dotenv, toml, caddyfile, groovy, makefile) since Monaco ships no
// built-in language for them. See monaco-setup.ts for the tokenizers.

export interface LanguageInfo {
  /** Monaco language id to pass to the editor. */
  id: string
  /** Human-readable label shown in the status strip and language picker. */
  label: string
}

const EXT_LANG: Record<string, LanguageInfo> = {
  js: { id: 'javascript', label: 'JavaScript' },
  mjs: { id: 'javascript', label: 'JavaScript' },
  cjs: { id: 'javascript', label: 'JavaScript' },
  jsx: { id: 'javascript', label: 'TypeScript JSX' },
  ts: { id: 'typescript', label: 'TypeScript' },
  tsx: { id: 'typescript', label: 'TypeScript JSX' },
  html: { id: 'html', label: 'HTML' },
  htm: { id: 'html', label: 'HTML' },
  css: { id: 'css', label: 'CSS' },
  scss: { id: 'scss', label: 'SCSS' },
  less: { id: 'less', label: 'Less' },
  json: { id: 'json', label: 'JSON' },
  jsonc: { id: 'json', label: 'JSON' },
  md: { id: 'markdown', label: 'Markdown' },
  markdown: { id: 'markdown', label: 'Markdown' },
  py: { id: 'python', label: 'Python' },
  php: { id: 'php', label: 'PHP' },
  go: { id: 'go', label: 'Go' },
  rs: { id: 'rust', label: 'Rust' },
  java: { id: 'java', label: 'Java' },
  yml: { id: 'yaml', label: 'YAML' },
  yaml: { id: 'yaml', label: 'YAML' },
  toml: { id: 'ferry-toml', label: 'TOML' },
  sh: { id: 'shell', label: 'Shell' },
  bash: { id: 'shell', label: 'Shell' },
  zsh: { id: 'shell', label: 'Shell' },
  sql: { id: 'sql', label: 'SQL' },
  xml: { id: 'xml', label: 'XML' },
  svg: { id: 'xml', label: 'XML' },
  ini: { id: 'ini', label: 'Ini' },
  service: { id: 'ini', label: 'Ini' },
  c: { id: 'c', label: 'C' },
  h: { id: 'c', label: 'C' },
  cpp: { id: 'cpp', label: 'C++' },
  hpp: { id: 'cpp', label: 'C++' },
  cs: { id: 'csharp', label: 'C#' },
  rb: { id: 'ruby', label: 'Ruby' },
  txt: { id: 'plaintext', label: 'Plain text' },
}

/** Exact (lowercased) basename matches, checked before extension lookup. */
const NAME_LANG: Record<string, LanguageInfo> = {
  dockerfile: { id: 'dockerfile', label: 'Dockerfile' },
  makefile: { id: 'ferry-makefile', label: 'Makefile' },
  gnumakefile: { id: 'ferry-makefile', label: 'Makefile' },
  '.bashrc': { id: 'shell', label: 'Shell' },
  '.zshrc': { id: 'shell', label: 'Shell' },
  '.profile': { id: 'shell', label: 'Shell' },
  '.bash_profile': { id: 'shell', label: 'Shell' },
  'nginx.conf': { id: 'ferry-nginx', label: 'Nginx' },
  caddyfile: { id: 'ferry-caddyfile', label: 'Caddyfile' },
  jenkinsfile: { id: 'ferry-groovy', label: 'Jenkinsfile (Groovy)' },
  'docker-compose.yml': { id: 'yaml', label: 'YAML' },
  'docker-compose.yaml': { id: 'yaml', label: 'YAML' },
  '.gitignore': { id: 'plaintext', label: 'Plain text' },
}

function isNginxPath(path: string): boolean {
  const p = path.toLowerCase().replace(/\\/g, '/')
  return /\/nginx(\/|$)/.test(p) || /\/sites-available\//.test(p) || /\/sites-enabled\//.test(p)
}

/** Detects the Monaco language + human label for a (virtual) file path. */
export function detectLanguage(path: string): LanguageInfo {
  const base = path.split('/').pop() ?? path
  const lowerBase = base.toLowerCase()

  if (NAME_LANG[lowerBase]) return NAME_LANG[lowerBase]
  if (lowerBase.startsWith('.env')) return { id: 'ferry-dotenv', label: 'Dotenv' }
  if (lowerBase === 'dockerfile' || lowerBase.startsWith('dockerfile.')) return { id: 'dockerfile', label: 'Dockerfile' }

  // Files that live under sites-available/sites-enabled are nginx server
  // blocks regardless of extension (commonly named "default", "myapp").
  if (isNginxPath(path) && !lowerBase.includes('.')) return { id: 'ferry-nginx', label: 'Nginx' }

  const dot = lowerBase.lastIndexOf('.')
  if (dot === -1) return { id: 'plaintext', label: 'Plain text' }
  const ext = lowerBase.slice(dot + 1)

  if (ext === 'conf') {
    return isNginxPath(path) ? { id: 'ferry-nginx', label: 'Nginx' } : { id: 'plaintext', label: 'Plain text' }
  }

  return EXT_LANG[ext] ?? { id: 'plaintext', label: 'Plain text' }
}

/** Flat, de-duplicated-by-label list for the searchable language picker. */
export const LANGUAGE_OPTIONS: LanguageInfo[] = [
  { id: 'typescript', label: 'TypeScript' },
  { id: 'javascript', label: 'JavaScript' },
  { id: 'typescript', label: 'TypeScript JSX' },
  { id: 'ferry-nginx', label: 'Nginx' },
  { id: 'ferry-dotenv', label: 'Dotenv' },
  { id: 'dockerfile', label: 'Dockerfile' },
  { id: 'shell', label: 'Shell' },
  { id: 'yaml', label: 'YAML' },
  { id: 'ferry-toml', label: 'TOML' },
  { id: 'markdown', label: 'Markdown' },
  { id: 'python', label: 'Python' },
  { id: 'php', label: 'PHP' },
  { id: 'go', label: 'Go' },
  { id: 'rust', label: 'Rust' },
  { id: 'java', label: 'Java' },
  { id: 'sql', label: 'SQL' },
  { id: 'html', label: 'HTML' },
  { id: 'css', label: 'CSS' },
  { id: 'scss', label: 'SCSS' },
  { id: 'json', label: 'JSON' },
  { id: 'xml', label: 'XML' },
  { id: 'ini', label: 'Ini' },
  { id: 'ferry-caddyfile', label: 'Caddyfile' },
  { id: 'ferry-groovy', label: 'Jenkinsfile (Groovy)' },
  { id: 'ferry-makefile', label: 'Makefile' },
  { id: 'c', label: 'C' },
  { id: 'cpp', label: 'C++' },
  { id: 'csharp', label: 'C#' },
  { id: 'ruby', label: 'Ruby' },
  { id: 'less', label: 'Less' },
  { id: 'plaintext', label: 'Plain text' },
]
