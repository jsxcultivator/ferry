// Single entry point for Monaco: configures the local bundle (no CDN),
// registers custom Monarch tokenizers for languages Monaco ships without
// one (nginx, dotenv, toml, Caddyfile, Jenkinsfile/groovy, Makefile), and
// the ferry-light/ferry-dark themes matching docs/DESIGN.md. Imported only
// by the lazy editor chunk.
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
        [/\$[a-zA-Z_][a-zA-Z0-9_]*/, 'variable'],
        [/[{};]/, 'delimiter'],
        [/"[^"]*"/, 'string'],
        [/'[^']*'/, 'string'],
        [/\b(server|location|http|events|upstream|if|map|server_name|listen|root|index|proxy_pass|return|rewrite|include|error_page|ssl_certificate|ssl_certificate_key|try_files|gzip|worker_processes|worker_connections)\b/, 'keyword'],
        [/[a-zA-Z_][a-zA-Z0-9_.-]*/, 'identifier'],
        [/[0-9]+/, 'number'],
      ],
    },
  })

  monaco.languages.register({ id: 'ferry-dotenv' })
  monaco.languages.setMonarchTokensProvider('ferry-dotenv', {
    tokenizer: {
      root: [
        [/#.*$/, 'comment'],
        [/^export\b/, 'keyword'],
        [/^[A-Za-z_][A-Za-z0-9_]*(?==)/, 'variable'],
        [/=/, 'operator'],
        [/"[^"]*"/, 'string'],
        [/'[^']*'/, 'string'],
        [/.*/, 'string'],
      ],
    },
  })

  // TOML: Monaco has no built-in language for it.
  monaco.languages.register({ id: 'ferry-toml' })
  monaco.languages.setMonarchTokensProvider('ferry-toml', {
    tokenizer: {
      root: [
        [/#.*$/, 'comment'],
        [/^\s*\[\[?[^\]]+\]\]?/, 'type'],
        [/[A-Za-z0-9_.-]+(?=\s*=)/, 'variable'],
        [/=/, 'operator'],
        [/"""[\s\S]*?"""/, 'string'],
        [/"[^"]*"/, 'string'],
        [/'[^']*'/, 'string'],
        [/\btrue\b|\bfalse\b/, 'keyword'],
        [/-?\d{4}-\d{2}-\d{2}([T ]\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})?)?/, 'number'],
        [/-?\d+(\.\d+)?/, 'number'],
        [/[[\]{},]/, 'delimiter'],
      ],
    },
  })

  // Caddyfile: directive-based config, simple tokenizer per spec.
  monaco.languages.register({ id: 'ferry-caddyfile' })
  monaco.languages.setMonarchTokensProvider('ferry-caddyfile', {
    tokenizer: {
      root: [
        [/#.*$/, 'comment'],
        [/[{}]/, 'delimiter'],
        [/\{\$?[a-zA-Z_][a-zA-Z0-9_.]*\}/, 'variable'],
        [/"[^"]*"/, 'string'],
        [/\b(reverse_proxy|file_server|encode|tls|root|redir|handle|header|log|respond|rewrite|import)\b/, 'keyword'],
        [/[a-zA-Z_][a-zA-Z0-9_.:/-]*/, 'identifier'],
      ],
    },
  })

  // Jenkinsfile: Groovy-ish pipeline DSL. No built-in Groovy grammar, so a
  // light approximation that highlights the pipeline DSL keywords and
  // strings/comments reasonably well.
  monaco.languages.register({ id: 'ferry-groovy' })
  monaco.languages.setMonarchTokensProvider('ferry-groovy', {
    tokenizer: {
      root: [
        [/\/\/.*$/, 'comment'],
        [/\/\*/, 'comment', '@comment'],
        [/'''[\s\S]*?'''|"""[\s\S]*?"""/, 'string'],
        [/"[^"]*"/, 'string'],
        [/'[^']*'/, 'string'],
        [/\b(pipeline|agent|stages|stage|steps|post|environment|parameters|when|script|def|class|if|else|for|while|return|import|try|catch|finally|new)\b/, 'keyword'],
        [/\b(any|none|always|success|failure|changed)\b/, 'type'],
        [/\d+/, 'number'],
        [/[{}()[\]]/, 'delimiter'],
        [/[a-zA-Z_$][\w$]*/, 'identifier'],
      ],
      comment: [
        [/[^/*]+/, 'comment'],
        [/\*\//, 'comment', '@pop'],
        [/[/*]/, 'comment'],
      ],
    },
  })

  // Makefile: tabs matter, targets, variables, comments.
  monaco.languages.register({ id: 'ferry-makefile' })
  monaco.languages.setMonarchTokensProvider('ferry-makefile', {
    tokenizer: {
      root: [
        [/#.*$/, 'comment'],
        [/^[a-zA-Z0-9_.%-]+(?=\s*:(?!=))/, 'type'],
        [/\$[({][^})]*[)}]/, 'variable'],
        [/\$[@^<*]/, 'variable'],
        [/^[A-Za-z_][A-Za-z0-9_]*(?=\s*[:+?]?=)/, 'variable'],
        [/\b(ifeq|ifneq|ifdef|ifndef|else|endif|include|export|.PHONY)\b/, 'keyword'],
        [/".*?"/, 'string'],
        [/.*/, 'string'],
      ],
    },
  })

  defineThemes()
}

// Restrained syntax palette per docs/DESIGN.md: achromatic UI, colour used
// sparingly and only inside code content (never reusing --signal, which is
// reserved for focus/drop-target/progress chrome).
function defineThemes() {
  monaco.editor.defineTheme('ferry-light', {
    base: 'vs',
    inherit: true,
    rules: [
      { token: 'comment', foreground: '8C8C8C', fontStyle: 'italic' },
      { token: 'string', foreground: '2F6F4E' },
      { token: 'keyword', foreground: '1A3E8C', fontStyle: 'bold' },
      { token: 'number', foreground: '9C5A12' },
      { token: 'type', foreground: '1A3E8C' },
      { token: 'variable', foreground: '5B5B5B' },
      { token: 'delimiter', foreground: '5B5B5B' },
      { token: 'operator', foreground: '5B5B5B' },
      { token: 'identifier', foreground: '161616' },
      { token: 'tag', foreground: '1A3E8C' },
      { token: 'attribute.name', foreground: '9C5A12' },
    ],
    colors: {
      'editor.background': '#FFFFFF',
      'editor.foreground': '#161616',
      'editorLineNumber.foreground': '#8C8C8C',
      'editorLineNumber.activeForeground': '#161616',
      'editor.selectionBackground': '#16161626',
      'editor.inactiveSelectionBackground': '#16161614',
      'editor.lineHighlightBackground': '#00000007',
      'editor.lineHighlightBorder': '#00000000',
      'editorCursor.foreground': '#161616',
      'editorWhitespace.foreground': '#8C8C8C40',
      'editorIndentGuide.background': '#E0E0E0',
      'editorIndentGuide.activeBackground': '#8C8C8C',
      'editorGutter.background': '#FFFFFF',
      'editorWidget.background': '#F3F3F3',
      'editorWidget.border': '#E0E0E0',
      'editorHoverWidget.background': '#F3F3F3',
      'editorHoverWidget.border': '#E0E0E0',
      'editorSuggestWidget.background': '#FFFFFF',
      'editorSuggestWidget.border': '#E0E0E0',
      'editorSuggestWidget.selectedBackground': '#EAEAEA',
      'editorBracketMatch.background': '#EAEAEA',
      'editorBracketMatch.border': '#8C8C8C',
      'scrollbarSlider.background': '#8C8C8C33',
      'scrollbarSlider.hoverBackground': '#8C8C8C55',
      'scrollbarSlider.activeBackground': '#8C8C8C66',
      'minimap.background': '#F3F3F3',
    },
  })

  monaco.editor.defineTheme('ferry-dark', {
    base: 'vs-dark',
    inherit: true,
    rules: [
      { token: 'comment', foreground: '6F6F6F', fontStyle: 'italic' },
      { token: 'string', foreground: '7FD9A8' },
      { token: 'keyword', foreground: '8FB4FF', fontStyle: 'bold' },
      { token: 'number', foreground: 'E0A868' },
      { token: 'type', foreground: '8FB4FF' },
      { token: 'variable', foreground: 'A3A3A3' },
      { token: 'delimiter', foreground: 'A3A3A3' },
      { token: 'operator', foreground: 'A3A3A3' },
      { token: 'identifier', foreground: 'EDEDED' },
      { token: 'tag', foreground: '8FB4FF' },
      { token: 'attribute.name', foreground: 'E0A868' },
    ],
    colors: {
      'editor.background': '#1B1B1B',
      'editor.foreground': '#EDEDED',
      'editorLineNumber.foreground': '#6F6F6F',
      'editorLineNumber.activeForeground': '#EDEDED',
      'editor.selectionBackground': '#EDEDED26',
      'editor.inactiveSelectionBackground': '#EDEDED14',
      'editor.lineHighlightBackground': '#FFFFFF07',
      'editor.lineHighlightBorder': '#00000000',
      'editorCursor.foreground': '#EDEDED',
      'editorWhitespace.foreground': '#6F6F6F40',
      'editorIndentGuide.background': '#2E2E2E',
      'editorIndentGuide.activeBackground': '#6F6F6F',
      'editorGutter.background': '#1B1B1B',
      'editorWidget.background': '#151515',
      'editorWidget.border': '#2E2E2E',
      'editorHoverWidget.background': '#151515',
      'editorHoverWidget.border': '#2E2E2E',
      'editorSuggestWidget.background': '#1B1B1B',
      'editorSuggestWidget.border': '#2E2E2E',
      'editorSuggestWidget.selectedBackground': '#242424',
      'editorBracketMatch.background': '#242424',
      'editorBracketMatch.border': '#6F6F6F',
      'scrollbarSlider.background': '#6F6F6F33',
      'scrollbarSlider.hoverBackground': '#6F6F6F55',
      'scrollbarSlider.activeBackground': '#6F6F6F66',
      'minimap.background': '#151515',
    },
  })
}

/** Shared default options applied by EditorPane; kept here so Save As / diff share them. */
export const FERRY_EDITOR_DEFAULTS: monaco.editor.IStandaloneEditorConstructionOptions = {
  fontFamily: "'JetBrains Mono Variable', ui-monospace, monospace",
  fontLigatures: false,
  cursorSmoothCaretAnimation: 'off',
  renderLineHighlight: 'line',
  smoothScrolling: false,
}
