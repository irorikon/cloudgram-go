import type { Component } from 'vue'
import {
  Archive,
  AudioLines,
  CodeXml,
  File as FileIcon,
  FileImage,
  FileText,
  Film,
  Folder,
  House,
} from 'lucide-vue-next'

export type PreviewKind = 'image' | 'video' | 'audio' | 'pdf' | 'markdown' | 'text' | 'code' | 'none'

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

const IMAGE_EXT = ['.jpg', '.jpeg', '.png', '.gif', '.webp', '.bmp', '.svg', '.avif', '.ico']
const VIDEO_EXT = ['.mp4', '.webm', '.mov', '.m4v', '.mkv', '.avi', '.ts', '.flv']
const AUDIO_EXT = ['.mp3', '.wav', '.ogg', '.flac', '.aac', '.m4a', '.opus']
const MARKDOWN_EXT = ['.md', '.markdown', '.mdx']
const CODE_EXT = [
  '.js', '.mjs', '.cjs', '.jsx', '.ts', '.tsx', '.vue', '.css', '.scss', '.less',
  '.html', '.htm', '.xml', '.json', '.yaml', '.yml', '.toml', '.ini', '.conf',
  '.sh', '.bash', '.zsh', '.py', '.go', '.java', '.kt', '.rs', '.c', '.h', '.cpp',
  '.cs', '.php', '.rb', '.sql', '.dockerfile', '.gitignore', '.env', '.lua', '.swift',
]
const TEXT_EXT = ['.txt', '.log', '.csv', '.tsv', '.srt', '.vtt', '.nfo']
const ARCHIVE_EXT = ['.zip', '.rar', '.7z', '.tar', '.gz', '.bz2', '.xz']

function guessExt(fileName: string): string {
  const lower = (fileName || '').toLowerCase()
  const dot = lower.lastIndexOf('.')
  if (dot === -1) {
    return ''
  }
  return lower.slice(dot)
}

function previewOf(mimeType: string, ext: string): PreviewKind {
  const mime = (mimeType || '').toLowerCase()

  if (mime.startsWith('image/') || IMAGE_EXT.includes(ext)) {
    return 'image'
  }
  if (mime.startsWith('video/') || VIDEO_EXT.includes(ext)) {
    return 'video'
  }
  if (mime.startsWith('audio/') || AUDIO_EXT.includes(ext)) {
    return 'audio'
  }
  if (mime === 'application/pdf' || ext === '.pdf') {
    return 'pdf'
  }
  if (mime === 'text/markdown' || MARKDOWN_EXT.includes(ext)) {
    return 'markdown'
  }
  if (
    mime === 'application/json' ||
    mime === 'application/javascript' ||
    mime === 'application/xml' ||
    mime.startsWith('text/') ||
    CODE_EXT.includes(ext)
  ) {
    // text/html 等也以源码方式查看，避免直接渲染任意 HTML
    if (ext === '.html' || ext === '.htm' || mime === 'text/html') {
      return 'code'
    }
    if (TEXT_EXT.includes(ext) || mime === 'text/plain') {
      return 'text'
    }
    return 'code'
  }
  if (TEXT_EXT.includes(ext)) {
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
  '.ts': 'video/mp2t',
  '.flv': 'video/x-flv',
  '.mp3': 'audio/mpeg',
  '.wav': 'audio/wav',
  '.ogg': 'audio/ogg',
  '.flac': 'audio/flac',
  '.aac': 'audio/aac',
  '.m4a': 'audio/mp4',
  '.opus': 'audio/ogg',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.png': 'image/png',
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
  '.html': 'text/html',
  '.htm': 'text/html',
  '.xml': 'application/xml',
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
  const preview = previewOf(mimeType || '', ext)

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
    case 'code':
      return { icon: CodeXml, color: 'text-[var(--secondary)]', label: '代码', preview }
    case 'text':
      return { icon: FileText, color: 'text-[var(--text-secondary)]', label: '文本', preview }
    default:
      break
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
