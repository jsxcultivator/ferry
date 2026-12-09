// Single entry point for Monaco: configures the local bundle (no CDN),
// registers custom Monarch tokenizers for nginx conf and .env files, and the
// ferry-light/ferry-dark themes. Imported only by the lazy editor chunk.
import * as monaco from 'monaco-editor'
import { loader } from '@monaco-editor/react'

let configured = false

export function configureMonaco() {
  if (configured) return
  configured = true
  loader.config({ monaco })

  monaco.languages.register({ id: 'ferry-nginx' })
  monaco.languages.setMonarchTokensProvider('ferry-nginx', {
    tokenizer: {
      root: [
        [/#.*$/, 'comment'],
        [/\$[a-zA-Z_]+/, 'variable'],
        [/[{};]/, 'delimiter'],
        [/"[^"]*"/, 'string'],
        [/\b(server|location|http|events|upstream|if|map)\b/, 'keyword'],
        [/[a-zA-Z_][a-zA-Z0-9_]*/, 'identifier'],
      ],
    },
  })

  monaco.languages.register({ id: 'ferry-dotenv' })
  monaco.languages.setMonarchTokensProvider('ferry-dotenv', {
    tokenizer: {
      root: [
        [/#.*$/, 'comment'],
        [/^[A-Za-z_][A-Za-z0-9_]*(?==)/, 'variable'],
        [/=/, 'operator'],
        [/"[^"]*"/, 'string'],
        [/.*/, 'string'],
      ],
    },
  })

  monaco.editor.defineTheme('ferry-light', {
    base: 'vs',
    inherit: true,
    rules: [],
    colors: {
      'editor.background': '#FFFFFF',
      'editor.foreground': '#161616',
      'editorLineNumber.foreground': '#8C8C8C',
    },
  })
  monaco.editor.defineTheme('ferry-dark', {
    base: 'vs-dark',
    inherit: true,
    rules: [],
    colors: {
      'editor.background': '#1B1B1B',
      'editor.foreground': '#EDEDED',
      'editorLineNumber.foreground': '#6F6F6F',
    },
  })
}
