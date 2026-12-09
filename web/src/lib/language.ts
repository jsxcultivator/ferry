// Filename/extension -> Monaco language id, plus the set of extensions that
// need a custom Monarch tokenizer registered (nginx, dotenv) since Monaco
// ships no built-in language for them.

const EXT_MAP: Record<string, string> = {
  js: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  jsx: 'javascript',
  ts: 'typescript',
  tsx: 'typescript',
  html: 'html',
  htm: 'html',
  css: 'css',
  scss: 'scss',
  less: 'less',
  json: 'json',
  jsonc: 'json',
  md: 'markdown',
  markdown: 'markdown',
  py: 'python',
  php: 'php',
  go: 'go',
  rs: 'rust',
  java: 'java',
  yml: 'yaml',
  yaml: 'yaml',
  toml: 'toml',
  sh: 'shell',
  bash: 'shell',
  zsh: 'shell',
  sql: 'sql',
  conf: 'ferry-nginx',
  xml: 'xml',
  svg: 'xml',
  c: 'c',
  h: 'c',
  cpp: 'cpp',
  hpp: 'cpp',
  cs: 'csharp',
  rb: 'ruby',
  txt: 'plaintext',
}

const NAME_MAP: Record<string, string> = {
  dockerfile: 'dockerfile',
  makefile: 'plaintext',
  '.env': 'ferry-dotenv',
  '.gitignore': 'plaintext',
  'nginx.conf': 'ferry-nginx',
}

export function detectLanguage(filename: string): string {
  const base = filename.split('/').pop() ?? filename
  const lowerBase = base.toLowerCase()
  if (NAME_MAP[lowerBase]) return NAME_MAP[lowerBase]
  if (lowerBase.startsWith('.env')) return 'ferry-dotenv'
  if (lowerBase === 'dockerfile' || lowerBase.startsWith('dockerfile.')) return 'dockerfile'
  const dot = lowerBase.lastIndexOf('.')
  if (dot === -1) return 'plaintext'
  const ext = lowerBase.slice(dot + 1)
  return EXT_MAP[ext] ?? 'plaintext'
}

export const LANGUAGE_OPTIONS = [
  'plaintext', 'javascript', 'typescript', 'html', 'css', 'scss', 'less', 'json',
  'markdown', 'python', 'php', 'go', 'rust', 'java', 'yaml', 'toml', 'shell',
  'sql', 'xml', 'c', 'cpp', 'csharp', 'ruby', 'dockerfile', 'ferry-nginx', 'ferry-dotenv',
] as const
