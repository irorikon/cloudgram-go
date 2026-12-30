import type { Component } from 'vue'
import {
  Archive,
  AudioLines,
  BookOpenText,
  Braces,
  Captions,
  CodeXml,
  File as FileIcon,
  FileImage,
  FileSpreadsheet,
  FileText,
  Film,
  Folder,
  House,
  Presentation,
  Table2,
  Type,
} from 'lucide-vue-next'

export type PreviewKind =
  | 'image'
  | 'video'
  | 'audio'
  | 'pdf'
  | 'markdown'
  | 'text'
  | 'code'
  | 'json'
  | 'csv'
  | 'subtitle'
  | 'docx'
  | 'spreadsheet'
  | 'presentation'
  | 'font'
  | 'epub'
  | 'none'

export interface FileKind {
  /** 用于列表展示的图标 */
  icon: Component
  /** 图标颜色 class */
  color: string
  /** 行内类型文字 */
  label: string
  /** 预览方式 */
  preview: PreviewKind
}

const IMAGE_EXT = [
  '.jpg', '.jpeg', '.jfif', '.png', '.apng', '.gif', '.webp', '.bmp', '.svg', '.avif', '.ico',
]
const VIDEO_EXT = [
  '.mp4', '.webm', '.mov', '.m4v', '.mkv', '.avi', '.ogv', '.3gp', '.mpeg', '.mpg', '.flv', '.wmv',
  '.m2ts',
]

const AUDIO_EXT = [
  '.mp3', '.wav', '.ogg', '.oga', '.flac', '.aac', '.m4a', '.opus', '.aiff', '.aif',
]
const MARKDOWN_EXT = ['.md', '.markdown', '.mdx', '.mdown', '.mkd']
const JSON_EXT = [
  '.json', '.jsonc', '.json5', '.ndjson', '.geojson', '.topojson', '.har', '.ipynb', '.webmanifest',
]
const CSV_EXT = ['.csv', '.tsv']
const SUBTITLE_EXT = ['.srt', '.vtt', '.ass', '.ssa', '.lrc']
const DOCX_EXT = ['.docx', '.docm', '.dotx', '.dotm']
const LEGACY_WORD_EXT = ['.doc']
const SPREADSHEET_EXT = ['.xlsx', '.xls', '.xlsm', '.xlsb', '.xltx', '.xltm', '.ods']
const PRESENTATION_EXT = ['.pptx', '.pptm', '.ppsx', '.potx']
const LEGACY_PRESENTATION_EXT = ['.ppt', '.odp']
const EPUB_EXT = ['.epub']
const FONT_EXT = ['.ttf', '.otf', '.woff', '.woff2']
const ARCHIVE_EXT = [
  '.zip', '.cbz', '.rar', '.7z', '.tar', '.gz', '.tgz', '.bz2', '.xz', '.zst', '.cab', '.iso',
]
const CODE_EXT = [
  '.js', '.mjs', '.cjs', '.jsx', '.ts', '.mts', '.cts', '.tsx', '.vue', '.svelte', '.astro',
  '.css', '.scss', '.sass', '.less', '.styl',
  '.html', '.htm', '.xhtml', '.xml', '.xsl', '.xslt', '.xsd', '.plist',
  '.yaml', '.yml', '.toml', '.ini', '.cfg', '.conf', '.properties', '.jsonnet',
  '.sh', '.bash', '.zsh', '.fish', '.ps1', '.bat', '.cmd',
  '.py', '.pyw', '.go', '.java', '.kt', '.kts', '.scala', '.groovy', '.rs',
  '.c', '.h', '.cc', '.cpp', '.cxx', '.hpp', '.hh', '.cs', '.fs', '.vb',
  '.php', '.rb', '.pl', '.pm', '.r', '.lua', '.swift', '.dart', '.m', '.mm',
  '.sql', '.graphql', '.gql', '.proto', '.dockerfile', '.makefile', '.cmake', '.gradle',
  '.ex', '.exs', '.erl', '.clj', '.hs', '.ml', '.asm', '.s', '.v', '.vhd', '.verilog',
  '.zig', '.nim', '.jl', '.tf', '.hcl', '.nginx', '.env',
  '.gitignore', '.gitattributes', '.editorconfig', '.npmrc', '.babelrc', '.eslintrc',
]
const CODE_FILE_NAMES = [
  'dockerfile', 'makefile', 'cmakelists.txt', 'gemfile', 'rakefile', 'procfile',
  'vagrantfile', 'jenkinsfile', 'nginx.conf',
]
const TEXT_EXT = ['.txt', '.text', '.log', '.nfo', '.asc', '.me', '.readme']

function guessExt(fileName: string): string {
  const lower = (fileName || '').toLowerCase()
  const dot = lower.lastIndexOf('.')
  if (dot === -1) {
    return ''
  }
  return lower.slice(dot)
}



function previewOf(fileName: string, mimeType: string, ext: string): PreviewKind {
  const mime = (mimeType || '').toLowerCase().trim()
  const lowerName = (fileName || '').toLowerCase()
  const baseName = lowerName.split('/').pop() ?? lowerName
  const hasExt = (list: string[]) => list.includes(ext)

  if (mime.startsWith('image/') || hasExt(IMAGE_EXT)) {
    return 'image'
  }
  if (mime.startsWith('video/') || hasExt(VIDEO_EXT)) {
    return 'video'
  }
  if (mime.startsWith('audio/') || hasExt(AUDIO_EXT)) {
    return 'audio'
  }
  if (mime === 'application/pdf' || ext === '.pdf') {
    return 'pdf'
  }

  // 办公文档：只对浏览器可解析的 OOXML / ODF 格式开放预览，旧版二进制 .doc / .ppt 仅提供下载
  if (
    hasExt(DOCX_EXT) ||
    mime.includes('wordprocessingml') ||
    mime.includes('ms-word')
  ) {
    return 'docx'
  }
  if (
    hasExt(SPREADSHEET_EXT) ||
    mime.includes('spreadsheetml') ||
    mime.includes('ms-excel') ||
    mime.includes('opendocument.spreadsheet')
  ) {
    return 'spreadsheet'
  }
  if (
    hasExt(PRESENTATION_EXT) ||
    mime.includes('presentationml') ||
    mime.includes('ms-powerpoint') ||
    mime.includes('opendocument.presentation')
  ) {
    return 'presentation'
  }
  if (hasExt(EPUB_EXT) || mime === 'application/epub+zip') {
    return 'epub'
  }

  if (
    mime === 'application/json' ||
    mime.endsWith('+json') ||
    mime === 'application/ld+json' ||
    mime === 'application/x-ndjson' ||
    hasExt(JSON_EXT)
  ) {
    return 'json'
  }
  if (
    mime === 'text/csv' ||
    mime === 'text/tab-separated-values' ||
    mime === 'application/csv' ||
    hasExt(CSV_EXT)
  ) {
    return 'csv'
  }
  if (
    mime === 'text/vtt' ||
    mime === 'application/x-subrip' ||
    mime === 'application/ttml+xml' ||
    hasExt(SUBTITLE_EXT)
  ) {
    return 'subtitle'
  }
  if (mime === 'text/markdown' || mime === 'text/x-markdown' || hasExt(MARKDOWN_EXT)) {
    return 'markdown'
  }
  if (
    mime.startsWith('font/') ||
    mime.startsWith('application/font') ||
    mime.startsWith('application/x-font') ||
    hasExt(FONT_EXT)
  ) {
    return 'font'
  }
  // 压缩包（ZIP 等）不提供在线预览：解析目录需要拉取完整文件，直接下载更合适

  if (
    mime === 'application/json' ||
    mime === 'application/javascript' ||
    mime === 'application/xml' ||
    mime === 'text/xml' ||
    mime === 'text/html' ||
    mime === 'text/css' ||
    mime === 'image/svg+xml' ||
    hasExt(CODE_EXT) ||
    CODE_FILE_NAMES.includes(baseName)
  ) {
    // text/html、SVG 等以源码方式查看，避免直接渲染任意文档
    return 'code'
  }
  if (hasExt(TEXT_EXT) || mime.startsWith('text/')) {
    return 'text'
  }
  return 'none'
}

/** 常见扩展名 → MIME 兜底（部分浏览器对拖入文件 / 文件夹中的文件不提供 file.type） */
const MIME_BY_EXT: Record<string, string> = {
  '.mp4': 'video/mp4',
  '.m4v': 'video/x-m4v',
  '.mov': 'video/quicktime',
  '.webm': 'video/webm',
  '.mkv': 'video/x-matroska',
  '.avi': 'video/x-msvideo',
  '.ogv': 'video/ogg',
  '.m2ts': 'video/mp2t',
  '.flv': 'video/x-flv',
  '.mp3': 'audio/mpeg',
  '.wav': 'audio/wav',
  '.ogg': 'audio/ogg',
  '.oga': 'audio/ogg',
  '.flac': 'audio/flac',
  '.aac': 'audio/aac',
  '.m4a': 'audio/mp4',
  '.opus': 'audio/ogg',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.jfif': 'image/jpeg',
  '.png': 'image/png',
  '.apng': 'image/apng',
  '.gif': 'image/gif',
  '.webp': 'image/webp',
  '.bmp': 'image/bmp',
  '.svg': 'image/svg+xml',
  '.avif': 'image/avif',
  '.ico': 'image/x-icon',
  '.pdf': 'application/pdf',
  '.txt': 'text/plain',
  '.md': 'text/markdown',
  '.json': 'application/json',
  '.csv': 'text/csv',
  '.tsv': 'text/tab-separated-values',
  '.srt': 'application/x-subrip',
  '.vtt': 'text/vtt',
  '.html': 'text/html',
  '.htm': 'text/html',
  '.xml': 'application/xml',
  '.docx': 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
  '.docm': 'application/vnd.ms-word.document.macroEnabled.12',
  '.xlsx': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  '.xls': 'application/vnd.ms-excel',
  '.xlsm': 'application/vnd.ms-excel.sheet.macroEnabled.12',
  '.ods': 'application/vnd.oasis.opendocument.spreadsheet',
  '.pptx': 'application/vnd.openxmlformats-officedocument.presentationml.presentation',
  '.pptm': 'application/vnd.ms-powerpoint.presentation.macroEnabled.12',
  '.epub': 'application/epub+zip',
  '.zip': 'application/zip',
  '.ttf': 'font/ttf',
  '.otf': 'font/otf',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
}

/** 根据文件名推断 MIME 类型，未知时返回空字符串 */
export function mimeFromFileName(fileName: string): string {
  return MIME_BY_EXT[guessExt(fileName)] ?? ''
}

/** 根据文件信息解析图标与预览方式 */
export function resolveFileKind(isDir: boolean, fileName: string, mimeType?: string, root?: boolean): FileKind {
  if (isDir) {
    return {
      icon: root ? House : Folder,
      color: root ? 'text-[var(--primary)]' : 'text-[var(--warning)]',
      label: '文件夹',
      preview: 'none',
    }
  }

  const ext = guessExt(fileName)
  const preview = previewOf(fileName, mimeType || '', ext)

  switch (preview) {
    case 'image':
      return { icon: FileImage, color: 'text-[var(--secondary)]', label: '图片', preview }
    case 'video':
      return { icon: Film, color: 'text-[var(--tertiary)]', label: '视频', preview }
    case 'audio':
      return { icon: AudioLines, color: 'text-[var(--primary)]', label: '音频', preview }
    case 'pdf':
      return { icon: FileText, color: 'text-[var(--danger)]', label: 'PDF', preview }
    case 'markdown':
      return { icon: FileText, color: 'text-[var(--text-secondary)]', label: 'Markdown', preview }
    case 'json':
      return { icon: Braces, color: 'text-[var(--warning)]', label: 'JSON', preview }
    case 'csv':
      return { icon: Table2, color: 'text-[var(--success)]', label: '表格', preview }
    case 'subtitle':
      return { icon: Captions, color: 'text-[var(--tertiary)]', label: '字幕', preview }
    case 'docx':
      return { icon: FileText, color: 'text-[var(--secondary)]', label: 'Word 文档', preview }
    case 'spreadsheet':
      return { icon: FileSpreadsheet, color: 'text-[var(--success)]', label: '电子表格', preview }
    case 'presentation':
      return { icon: Presentation, color: 'text-[var(--warning)]', label: '演示文稿', preview }
    case 'font':
      return { icon: Type, color: 'text-[var(--tertiary)]', label: '字体', preview }
    case 'epub':
      return { icon: BookOpenText, color: 'text-[var(--secondary)]', label: 'EPUB', preview }
    case 'code':
      return { icon: CodeXml, color: 'text-[var(--secondary)]', label: '代码', preview }
    case 'text':
      return { icon: FileText, color: 'text-[var(--text-secondary)]', label: '文本', preview }
    default:
      break
  }

  if (LEGACY_WORD_EXT.includes(ext)) {
    return { icon: FileText, color: 'text-[var(--secondary)]', label: 'Word 文档', preview: 'none' }
  }
  if (LEGACY_PRESENTATION_EXT.includes(ext)) {
    return { icon: Presentation, color: 'text-[var(--warning)]', label: '演示文稿', preview: 'none' }
  }
  if (ARCHIVE_EXT.includes(ext)) {
    return { icon: Archive, color: 'text-[var(--warning)]', label: '压缩包', preview: 'none' }
  }

  return { icon: FileIcon, color: 'text-[var(--text-secondary)]', label: '文件', preview: 'none' }
}

/** 是否支持浏览器内预览 */
export function canPreview(isDir: boolean, fileName: string, mimeType?: string): boolean {
  if (isDir) {
    return false
  }
  return resolveFileKind(false, fileName, mimeType).preview !== 'none'
}
