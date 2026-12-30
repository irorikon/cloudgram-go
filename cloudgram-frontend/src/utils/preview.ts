import DOMPurify from 'dompurify'

/** 文本 / 代码 / Markdown 预览最多读取的字节数（与后端 Range 读取配合） */
export const MAX_TEXT_PREVIEW_BYTES = 512 * 1024
/** 办公文档在线解析的大小上限，避免浏览器因超大文件占用过多内存 */
export const MAX_DOCX_PREVIEW_BYTES = 40 * 1024 * 1024
export const MAX_SPREADSHEET_PREVIEW_BYTES = 40 * 1024 * 1024
export const MAX_PRESENTATION_PREVIEW_BYTES = 60 * 1024 * 1024
export const MAX_EPUB_PREVIEW_BYTES = 80 * 1024 * 1024
export const MAX_FONT_PREVIEW_BYTES = 20 * 1024 * 1024

export function fileNameExt(fileName: string): string {
  const lower = (fileName || '').toLowerCase()
  const dot = lower.lastIndexOf('.')
  return dot === -1 ? '' : lower.slice(dot)
}

/** 常见代码扩展名 → highlight.js 语言名 */
const LANGUAGE_BY_EXT: Record<string, string> = {
  '.js': 'javascript',
  '.mjs': 'javascript',
  '.cjs': 'javascript',
  '.jsx': 'javascript',
  '.ts': 'typescript',
  '.mts': 'typescript',
  '.cts': 'typescript',
  '.tsx': 'typescript',
  '.vue': 'xml',
  '.svelte': 'xml',
  '.astro': 'xml',
  '.css': 'css',
  '.scss': 'scss',
  '.sass': 'scss',
  '.less': 'less',
  '.styl': 'css',
  '.html': 'xml',
  '.htm': 'xml',
  '.xhtml': 'xml',
  '.xml': 'xml',
  '.xsl': 'xml',
  '.xslt': 'xml',
  '.xsd': 'xml',
  '.plist': 'xml',
  '.svg': 'xml',
  '.yaml': 'yaml',
  '.yml': 'yaml',
  '.toml': 'ini',
  '.ini': 'ini',
  '.cfg': 'ini',
  '.conf': 'ini',
  '.properties': 'ini',
  '.env': 'ini',
  '.json': 'json',
  '.jsonc': 'json',
  '.json5': 'json',
  '.ndjson': 'json',
  '.geojson': 'json',
  '.sh': 'bash',
  '.bash': 'bash',
  '.zsh': 'bash',
  '.fish': 'bash',
  '.py': 'python',
  '.pyw': 'python',
  '.go': 'go',
  '.java': 'java',
  '.kt': 'kotlin',
  '.kts': 'kotlin',
  '.scala': 'java',
  '.groovy': 'java',
  '.rs': 'rust',
  '.c': 'c',
  '.h': 'c',
  '.cc': 'cpp',
  '.cpp': 'cpp',
  '.cxx': 'cpp',
  '.hpp': 'cpp',
  '.hh': 'cpp',
  '.cs': 'csharp',
  '.php': 'php',
  '.rb': 'ruby',
  '.pl': 'perl',
  '.pm': 'perl',
  '.r': 'r',
  '.lua': 'lua',
  '.swift': 'swift',
  '.sql': 'sql',
  '.graphql': 'graphql',
  '.gql': 'graphql',
  '.makefile': 'makefile',
  '.dockerfile': 'bash',
  '.diff': 'diff',
  '.patch': 'diff',
}

const LANGUAGE_BY_NAME: Record<string, string> = {
  dockerfile: 'bash',
  makefile: 'makefile',
  'cmakelists.txt': 'bash',
  gemfile: 'ruby',
  rakefile: 'ruby',
  procfile: 'bash',
}

/** 根据文件名推断 highlight.js 语言名，未知时返回空字符串走自动检测 */
export function detectCodeLanguage(fileName: string): string {
  const lower = (fileName || '').toLowerCase()
  const baseName = lower.split('/').pop() ?? lower
  return LANGUAGE_BY_NAME[baseName] ?? LANGUAGE_BY_EXT[fileNameExt(baseName)] ?? ''
}

/** 语言名 → 页面展示名称 */
export function languageLabel(language: string): string {
  if (!language) {
    return '纯文本'
  }
  const labels: Record<string, string> = {
    javascript: 'JavaScript',
    typescript: 'TypeScript',
    xml: 'HTML / XML',
    bash: 'Shell',
    csharp: 'C#',
    plaintext: '纯文本',
    objectivec: 'Objective-C',
  }
  return labels[language] ?? language.charAt(0).toUpperCase() + language.slice(1)
}

/** 净化 Markdown 等富文本生成的 HTML */
export function sanitizePreviewHtml(html: string): string {
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ['style', 'iframe', 'object', 'embed', 'form', 'meta', 'base', 'link'],
    FORBID_ATTR: ['srcdoc', 'formaction'],
    ALLOW_DATA_ATTR: false,
  }) as string
}

/**
 * 净化 Office 渲染结果。样式由 docx-preview 生成，单独限定在 sandbox iframe 中使用；
 * 这里仍会移除脚本、事件处理器、表单及未知协议，防止文档内嵌内容执行。
 */
export function sanitizeDocumentHtml(html: string): string {
  return DOMPurify.sanitize(html, {
    USE_PROFILES: { html: true },
    ADD_TAGS: ['style'],
    ADD_ATTR: ['target'],
    FORBID_TAGS: ['script', 'iframe', 'object', 'embed', 'form', 'meta', 'base', 'link', 'input'],
    FORBID_ATTR: ['srcdoc', 'formaction'],
    ALLOW_DATA_ATTR: false,
  }) as string
}

/** 生成带 CSP 的独立文档 html，用于在 sandbox iframe 中展示不可信文档 */
export function sandboxedDocument(bodyHtml: string, title: string): string {
  const safeTitle = title.replace(/[<>&"]/g, '')
  return `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data: blob:; style-src 'unsafe-inline'; font-src data: blob:; form-action 'none'; base-uri 'none'">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${safeTitle}</title>
</head>
<body>${sanitizeDocumentHtml(bodyHtml)}</body>
</html>`
}

/** 读取 JSZip 条目的未压缩大小（JSZip 未在公开类型中暴露该字段） */
export function zipEntryUncompressedSize(entry: unknown): number {
  const data = (entry as { _data?: { uncompressedSize?: number } })._data
  return typeof data?.uncompressedSize === 'number' ? data.uncompressedSize : 0
}

/** 解析 zip 内相对路径（处理 ./、../ 与 URL 编码） */
export function resolveZipPath(baseDir: string, target: string): string {
  const rawTarget = (target || '').split('#')[0]?.split('?')[0] ?? ''
  const parts = rawTarget.startsWith('/') ? [] : baseDir.split('/').filter(Boolean)
  for (const segment of rawTarget.replace(/^\//, '').split('/')) {
    if (!segment || segment === '.') continue
    if (segment === '..') {
      parts.pop()
      continue
    }
    try {
      parts.push(decodeURIComponent(segment))
    } catch {
      parts.push(segment)
    }
  }
  return parts.join('/')
}

const IMAGE_MIME_BY_EXT: Record<string, string> = {
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.jfif': 'image/jpeg',
  '.gif': 'image/gif',
  '.webp': 'image/webp',
  '.bmp': 'image/bmp',
  '.avif': 'image/avif',
  '.ico': 'image/x-icon',
}

/** 仅返回可在 <img> 中安全显示、且无需脚本的常见位图 MIME；SVG 不在此列 */
export function safeImageMime(fileName: string): string {
  return IMAGE_MIME_BY_EXT[fileNameExt(fileName)] ?? ''
}

/** 0 基列下标 → Excel 列名（A、B…Z、AA…） */
export function columnLabel(index: number): string {
  let n = index + 1
  let out = ''
  while (n > 0) {
    const rem = (n - 1) % 26
    out = String.fromCharCode(65 + rem) + out
    n = Math.floor((n - 1) / 26)
  }
  return out
}

/** 把文本转成 HTML 安全的纯文本（需要时用于内部兜底） */
export function escapeHtml(value: string): string {
  return value.replace(/[<>&"']/g, (ch) => {
    switch (ch) {
      case '<':
        return '&lt;'
      case '>':
        return '&gt;'
      case '&':
        return '&amp;'
      case '"':
        return '&quot;'
      default:
        return '&#39;'
    }
  })
}
