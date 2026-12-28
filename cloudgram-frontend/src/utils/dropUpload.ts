import { createFolder, exists } from '@/api/file'
import { UploadCanceledError, uploadFileToChannel } from '@/utils/uploader'
import { errorMessage } from '@/utils/toast'

/** 拖入的条目：文件或（可能嵌套的）目录 */
export interface DropEntry {
  name: string
  isDir: boolean
  file?: File
  children: DropEntry[]
}

export interface CollectedDrop {
  entries: DropEntry[]
  /** 无法读取的条目数量 */
  skipped: number
}

export interface DropUploadProgress {
  totalFiles: number
  finishedFiles: number
  failedFiles: number
  percent: number
  currentName: string
}

export interface DropUploadResult {
  succeeded: number
  failed: number
  skippedEmpty: number
  canceled: boolean
  errors: string[]
}

export interface RunDropUploadOptions {
  entries: DropEntry[]
  channelId: number
  parentId: string | null
  shouldCancel?: () => boolean
  onProgress?: (progress: DropUploadProgress) => void
}

interface ItemCapture {
  entry: FileSystemEntry | null
  file: File | null
}

function readFileEntry(entry: FileSystemFileEntry): Promise<File> {
  return new Promise((resolve, reject) => {
    entry.file(resolve, reject)
  })
}

/** 目录读取是分批的（每批可能有上限），需要循环读到空批次为止 */
function readDirectoryEntries(reader: FileSystemDirectoryReader): Promise<FileSystemEntry[]> {
  return new Promise((resolve, reject) => {
    const all: FileSystemEntry[] = []
    const readBatch = () => {
      reader.readEntries((batch) => {
        if (batch.length === 0) {
          resolve(all)
          return
        }
        all.push(...batch)
        readBatch()
      }, reject)
    }
    readBatch()
  })
}

async function readEntry(entry: FileSystemEntry, stats: { skipped: number }): Promise<DropEntry | null> {
  if (entry.isFile) {
    try {
      const file = await readFileEntry(entry as FileSystemFileEntry)
      return { name: file.name || entry.name, isDir: false, file, children: [] }
    } catch {
      stats.skipped += 1
      return null
    }
  }
  if (entry.isDirectory) {
    let children: FileSystemEntry[] = []
    try {
      children = await readDirectoryEntries((entry as FileSystemDirectoryEntry).createReader())
    } catch {
      stats.skipped += 1
    }
    const nodes: DropEntry[] = []
    for (const child of children) {
      const node = await readEntry(child, stats)
      if (node) {
        nodes.push(node)
      }
    }
    return { name: entry.name, isDir: true, children: nodes }
  }
  stats.skipped += 1
  return null
}

/**
 * 从拖放事件中收集文件与目录（目录递归展开并保留层级结构）。
 * 注意：DataTransferItem 只在事件回调同步阶段可靠，因此先同步取出所有 entry / File 再异步读取。
 */
export async function collectDropEntries(
  items: DataTransferItem[],
  fallbackFiles: File[]
): Promise<CollectedDrop> {
  const stats = { skipped: 0 }
  const captures: ItemCapture[] = []

  for (const item of items) {
    if (item.kind !== 'file') {
      continue
    }
    let entry: FileSystemEntry | null = null
    try {
      entry = typeof item.webkitGetAsEntry === 'function' ? item.webkitGetAsEntry() : null
    } catch {
      entry = null
    }
    captures.push(entry ? { entry, file: null } : { entry: null, file: item.getAsFile() })
  }

  const entries: DropEntry[] = []
  for (const capture of captures) {
    if (capture.entry) {
      const node = await readEntry(capture.entry, stats)
      if (node) {
        entries.push(node)
      }
      continue
    }
    if (capture.file) {
      entries.push({ name: capture.file.name, isDir: false, file: capture.file, children: [] })
    }
  }

  // 浏览器不支持目录条目（或没有 items）时退化为普通多文件
  if (captures.length === 0) {
    for (const file of fallbackFiles) {
      entries.push({ name: file.name, isDir: false, file, children: [] })
    }
  }

  return { entries, skipped: stats.skipped }
}

function flattenFiles(entries: DropEntry[]): File[] {
  const files: File[] = []
  const walk = (nodes: DropEntry[]) => {
    for (const node of nodes) {
      if (node.isDir) {
        walk(node.children)
        continue
      }
      if (node.file) {
        files.push(node.file)
      }
    }
  }
  walk(entries)
  return files
}

/** 在远端确保目录存在：已存在同名目录则复用，同名文件则报错 */
async function ensureRemoteFolder(
  name: string,
  parentId: string | null,
  channelId: number
): Promise<string> {
  const found = await exists(name, parentId, channelId)
  if (found?.exists && found.file) {
    if (found.file.is_dir) {
      return found.file.id
    }
    throw new Error(`已存在同名文件：${name}`)
  }
  const created = await createFolder(name, parentId, channelId)
  if (!created?.id) {
    throw new Error('创建文件夹失败')
  }
  return created.id
}

/**
 * 按拖入的目录层级递归创建远端文件夹，并逐个上传其中的文件。
 * 文件按顺序串行上传（与弹窗上传一致，避免触发频道限流）。
 */
export async function runDropUpload(options: RunDropUploadOptions): Promise<DropUploadResult> {
  const { entries, channelId, parentId, shouldCancel, onProgress } = options
  const allFiles = flattenFiles(entries)
  const uploadable = allFiles.filter((file) => file.size > 0)
  const totalBytes = uploadable.reduce((sum, file) => sum + file.size, 0)

  let finishedFiles = 0
  let failedFiles = 0
  let processedBytes = 0
  let currentBytes = 0
  let currentName = ''
  let canceled = false
  const errors: string[] = []

  const isCanceled = () => {
    if (!canceled && shouldCancel?.()) {
      canceled = true
    }
    return canceled
  }

  const emit = () => {
    if (canceled) {
      return
    }
    let percent = 0
    if (totalBytes > 0) {
      percent = Math.min(100, Math.round(((processedBytes + currentBytes) / totalBytes) * 100))
    } else if (uploadable.length > 0) {
      percent = Math.round(((finishedFiles + failedFiles) / uploadable.length) * 100)
    }
    onProgress?.({
      totalFiles: uploadable.length,
      finishedFiles,
      failedFiles,
      percent,
      currentName,
    })
  }

  async function processNodes(nodes: DropEntry[], remoteParentId: string | null) {
    for (const node of nodes) {
      if (isCanceled()) {
        return
      }
      if (node.isDir) {
        let dirId = ''
        try {
          dirId = await ensureRemoteFolder(node.name, remoteParentId, channelId)
        } catch (error) {
          errors.push(`${node.name}: ${errorMessage(error, '创建文件夹失败')}`)
          const nested = flattenFiles(node.children).filter((file) => file.size > 0)
          failedFiles += nested.length
          processedBytes += nested.reduce((sum, file) => sum + file.size, 0)
          emit()
          continue
        }
        await processNodes(node.children, dirId)
        if (canceled) {
          return
        }
        continue
      }

      const file = node.file
      if (!file || file.size === 0) {
        continue
      }
      currentName = file.name
      currentBytes = 0
      emit()
      try {
        await uploadFileToChannel(file, {
          channelId,
          parentId: remoteParentId,
          onProgress: (progress) => {
            currentBytes = Math.round((file.size * progress) / 100)
            emit()
          },
          shouldCancel: isCanceled,
        })
        finishedFiles += 1
      } catch (error) {
        if (error instanceof UploadCanceledError) {
          canceled = true
          currentBytes = 0
          return
        }
        failedFiles += 1
        errors.push(`${file.name}: ${errorMessage(error, '上传失败')}`)
      }
      processedBytes += file.size
      currentBytes = 0
      emit()
    }
  }

  emit()
  await processNodes(entries, parentId)
  if (!canceled) {
    currentName = ''
    currentBytes = 0
    emit()
  }

  return {
    succeeded: finishedFiles,
    failed: failedFiles,
    skippedEmpty: allFiles.length - uploadable.length,
    canceled,
    errors,
  }
}

