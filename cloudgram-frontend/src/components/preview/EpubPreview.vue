<template>
  <div class="flex min-h-0 flex-col">
    <div
      v-if="loading"
      class="flex min-h-[420px] items-center justify-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] text-xs text-[var(--text-muted)]"
    >
      <LoaderCircle :size="16" class="animate-spin" />
      正在解析 EPUB 电子书…
    </div>

    <div
      v-else-if="error"
      class="flex min-h-[320px] flex-col items-center justify-center gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-6 py-10 text-center"
    >
      <TriangleAlert :size="26" class="text-[var(--warning)]" />
      <p class="max-w-md text-xs break-words text-[var(--text-secondary)]">{{ error }}</p>
      <button v-if="!tooLarge" type="button" class="btn-secondary" @click="load">
        <RefreshCw :size="13" />
        重试
      </button>
    </div>

    <template v-else>
      <div class="flex min-h-0 flex-col gap-2">
        <div class="flex flex-wrap items-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-2">
          <div class="min-w-[160px] flex-1">
            <p class="truncate text-xs font-medium text-[var(--text-primary)]">{{ bookTitle }}</p>
            <p class="mt-0.5 truncate text-[11px] text-[var(--text-muted)]">
              {{ bookAuthor || '未知作者' }}
            </p>
          </div>

          <div class="flex max-w-full items-center gap-1">
            <button
              type="button"
              class="btn-icon"
              title="上一节"
              :disabled="activeIndex <= 0 || chapterLoading"
              @click="stepChapter(-1)"
            >
              <ChevronLeft :size="15" />
            </button>
            <select
              :value="activeIndex"
              class="input !w-auto max-w-[220px] !py-1.5 text-[11px]"
              aria-label="选择章节"
              :disabled="chapterLoading"
              @change="onChapterSelect"
            >
              <option v-for="(chapter, index) in chapters" :key="chapter.path" :value="index">
                {{ index + 1 }}. {{ chapter.label }}
              </option>
            </select>
            <button
              type="button"
              class="btn-icon"
              title="下一节"
              :disabled="activeIndex >= chapters.length - 1 || chapterLoading"
              @click="stepChapter(1)"
            >
              <ChevronRight :size="15" />
            </button>
          </div>

          <div class="flex shrink-0 items-center gap-1">
            <button type="button" class="btn-icon" title="缩小字号" @click="changeFontSize(-10)">
              <Minus :size="14" />
            </button>
            <span class="w-10 text-center font-mono text-[10px] text-[var(--text-muted)] tabular-nums">
              {{ fontSize }}%
            </span>
            <button type="button" class="btn-icon" title="放大字号" @click="changeFontSize(10)">
              <Plus :size="14" />
            </button>
          </div>
        </div>

        <div
          ref="readerRef"
          class="relative max-h-[66vh] min-h-[360px] overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-5 py-6 sm:px-8"
        >
          <div
            v-if="chapterError"
            class="flex min-h-[260px] flex-col items-center justify-center gap-3 text-center"
          >
            <TriangleAlert :size="24" class="text-[var(--warning)]" />
            <p class="max-w-sm text-xs break-words text-[var(--text-secondary)]">{{ chapterError }}</p>
            <button type="button" class="btn-secondary" @click="openChapter(activeIndex)">
              <RefreshCw :size="13" />
              重试
            </button>
          </div>

          <div
            v-else-if="chapterLoading"
            class="flex min-h-[260px] items-center justify-center gap-2 text-xs text-[var(--text-muted)]"
          >
            <LoaderCircle :size="16" class="animate-spin" />
            正在加载章节…
          </div>

          <article
            v-else
            class="epub-body markdown-body mx-auto max-w-[760px]"
            :style="{ fontSize: `${(16 * fontSize) / 100}px` }"
            @click="onContentClick"
            v-html="chapterHtml"
          />
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  ChevronLeft,
  ChevronRight,
  LoaderCircle,
  Minus,
  Plus,
  RefreshCw,
  TriangleAlert,
} from 'lucide-vue-next'
import DOMPurify from 'dompurify'
import JSZip from 'jszip'
import { fetchFileBlob } from '@/api/file'
import type { FileItem } from '@/types'
import {
  MAX_EPUB_PREVIEW_BYTES,
  resolveZipPath,
  safeImageMime,
  zipEntryUncompressedSize,
} from '@/utils/preview'
import { errorMessage } from '@/utils/toast'
import { formatSize } from '@/utils/format'

interface BookChapter {
  label: string
  path: string
  fromToc: boolean
}

interface ManifestItem {
  path: string
  mediaType: string
  properties: string
}

const MAX_XML_BYTES = 5 * 1024 * 1024
const MAX_CHAPTER_BYTES = 8 * 1024 * 1024
const MAX_IMAGE_BYTES = 8 * 1024 * 1024
const MAX_TOTAL_IMAGE_BYTES = 40 * 1024 * 1024
const MAX_CHAPTER_IMAGES = 24
const MAX_CACHED_CHAPTERS = 16

const props = defineProps<{
  file: FileItem
}>()

const loading = ref(true)
const error = ref('')
const tooLarge = ref(false)
const bookTitle = ref('')
const bookAuthor = ref('')
const chapters = ref<BookChapter[]>([])
const activeIndex = ref(0)
const chapterHtml = ref('')
const chapterLoading = ref(false)
const chapterError = ref('')
const fontSize = ref(100)
const readerRef = ref<HTMLElement | null>(null)

let zip: JSZip | null = null
let chapterPaths: string[] = []
let chapterCache = new Map<string, string>()
let requestToken = 0
let chapterToken = 0
let controller: AbortController | null = null
let extractedImageBytes = 0

function elementsByLocalName(root: Document | Element, localName: string): Element[] {
  return Array.from(root.getElementsByTagName('*')).filter((el) => el.localName === localName)
}

function dirOf(path: string): string {
  return path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : ''
}

function tocLabel(text: string): string {
  return text.replace(/\s+/g, ' ').trim().slice(0, 80)
}

async function load() {
  const token = ++requestToken
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  error.value = ''
  tooLarge.value = false
  bookTitle.value = ''
  bookAuthor.value = ''
  chapters.value = []
  activeIndex.value = 0
  chapterHtml.value = ''
  chapterError.value = ''
  zip = null
  chapterPaths = []
  chapterCache.clear()
  extractedImageBytes = 0

  if ((props.file.size || 0) > MAX_EPUB_PREVIEW_BYTES) {
    loading.value = false
    tooLarge.value = true
    error.value = `EPUB 文件超过 ${formatSize(MAX_EPUB_PREVIEW_BYTES)}，已跳过在线阅读，请下载后查看。`
    return
  }

  try {
    const blob = await fetchFileBlob(props.file.id, { signal: controller.signal })
    if (token !== requestToken) return
    const buffer = await blob.arrayBuffer()
    if (token !== requestToken) return
    const bookZip = await JSZip.loadAsync(buffer)
    if (token !== requestToken) return

    const readText = async (path: string, maxBytes: number): Promise<string | null> => {
      const entry = bookZip.file(path)
      if (!entry || zipEntryUncompressedSize(entry) > maxBytes) return null
      return entry.async('string')
    }
    const readXml = async (path: string): Promise<Document | null> => {
      const text = await readText(path, MAX_XML_BYTES)
      return text ? new DOMParser().parseFromString(text, 'application/xml') : null
    }

    const containerDoc = await readXml('META-INF/container.xml')
    let opfPath = containerDoc
      ? elementsByLocalName(containerDoc, 'rootfile')[0]?.getAttribute('full-path') || ''
      : ''
    if (!opfPath) {
      opfPath = Object.keys(bookZip.files).find((name) => name.toLowerCase().endsWith('.opf')) || ''
    }
    const opfDoc = opfPath ? await readXml(opfPath) : null
    if (!opfPath || !opfDoc) {
      throw new Error('EPUB 缺少 OPF 包描述文件，无法解析')
    }
    const opfDir = dirOf(opfPath)

    const metadata = elementsByLocalName(opfDoc, 'metadata')[0]
    const titleNode = (metadata ? elementsByLocalName(metadata, 'title')[0] : undefined) ??
      elementsByLocalName(opfDoc, 'title')[0]
    const creatorNode = (metadata ? elementsByLocalName(metadata, 'creator')[0] : undefined) ??
      elementsByLocalName(opfDoc, 'creator')[0]
    bookTitle.value = titleNode?.textContent?.trim() || props.file.name
    bookAuthor.value = creatorNode?.textContent?.trim() || ''

    const manifest = new Map<string, ManifestItem>()
    for (const item of elementsByLocalName(opfDoc, 'item')) {
      const id = item.getAttribute('id') || ''
      const href = item.getAttribute('href') || ''
      if (!id || !href) continue
      manifest.set(id, {
        path: resolveZipPath(opfDir, href),
        mediaType: item.getAttribute('media-type') || '',
        properties: item.getAttribute('properties') || '',
      })
    }

    const seenPaths = new Set<string>()
    for (const itemref of elementsByLocalName(opfDoc, 'itemref')) {
      if ((itemref.getAttribute('linear') || '').toLowerCase() === 'no') continue
      const item = manifest.get(itemref.getAttribute('idref') || '')
      if (item && bookZip.file(item.path) && !seenPaths.has(item.path)) {
        seenPaths.add(item.path)
        chapterPaths.push(item.path)
      }
    }
    if (chapterPaths.length === 0) {
      for (const item of manifest.values()) {
        if (!/x?html?/i.test(item.mediaType) || !bookZip.file(item.path) || seenPaths.has(item.path)) continue
        if (chapterPaths.length >= 200) break
        seenPaths.add(item.path)
        chapterPaths.push(item.path)
      }
    }
    if (chapterPaths.length === 0) {
      throw new Error('EPUB 中没有可阅读的章节')
    }

    const tocMap = new Map<string, string>()
    const ncxItem = Array.from(manifest.values()).find(
      (item) => item.mediaType === 'application/x-dtbncx+xml' || item.path.toLowerCase().endsWith('.ncx')
    )
    if (ncxItem) {
      const ncxDoc = await readXml(ncxItem.path)
      if (ncxDoc) {
        const ncxDir = dirOf(ncxItem.path)
        for (const navPoint of elementsByLocalName(ncxDoc, 'navPoint')) {
          const label = tocLabel(elementsByLocalName(navPoint, 'text')[0]?.textContent || '')
          const content = elementsByLocalName(navPoint, 'content')[0]
          const src = content?.getAttribute('src') || ''
          if (label && src) tocMap.set(resolveZipPath(ncxDir, src), label)
        }
      }
    }

    const navItem = Array.from(manifest.values()).find((item) =>
      item.properties.split(/\s+/).includes('nav')
    )
    if (navItem) {
      const navText = await readText(navItem.path, MAX_XML_BYTES)
      if (navText) {
        const navDoc = new DOMParser().parseFromString(navText, 'text/html')
        const navs = Array.from(navDoc.getElementsByTagName('nav'))
        const tocNav =
          navs.find((nav) =>
            ((nav.getAttribute('epub:type') || nav.getAttribute('type') || '').toLowerCase()).includes('toc')
          ) ?? navs[0]
        if (tocNav) {
          const navDir = dirOf(navItem.path)
          for (const anchor of Array.from(tocNav.querySelectorAll('a[href]'))) {
            const label = tocLabel(anchor.textContent || '')
            const href = anchor.getAttribute('href') || ''
            if (label && href) tocMap.set(resolveZipPath(navDir, href), label)
          }
        }
      }
    }

    const chapterList: BookChapter[] = chapterPaths.map((path, index) => {
      const label = tocMap.get(path)
      return {
        label: label || `第 ${index + 1} 节`,
        path,
        fromToc: Boolean(label),
      }
    })

    zip = bookZip
    chapters.value = chapterList
    activeIndex.value = 0
    await openChapter(0)
  } catch (err) {
    if (token !== requestToken) return
    zip = null
    error.value = errorMessage(err, 'EPUB 解析失败，请下载后使用电子书阅读器查看')
  } finally {
    if (token === requestToken) {
      loading.value = false
    }
  }
}

async function openChapter(index: number) {
  if (!zip || index < 0 || index >= chapterPaths.length) return
  chapterToken += 1
  const token = chapterToken
  activeIndex.value = index
  chapterError.value = ''
  const path = chapterPaths[index] ?? ''

  if (chapterCache.has(path)) {
    chapterHtml.value = chapterCache.get(path) ?? ''
    chapterLoading.value = false
    await nextTick()
    readerRef.value?.scrollTo({ top: 0 })
    return
  }

  chapterLoading.value = true
  chapterHtml.value = ''
  try {
    const entry = zip.file(path)
    if (!entry) throw new Error('章节文件不存在')
    if (zipEntryUncompressedSize(entry) > MAX_CHAPTER_BYTES) {
      throw new Error('章节文件过大，已跳过在线阅读')
    }
    const raw = await entry.async('string')
    if (token !== chapterToken) return

    const doc = new DOMParser().parseFromString(raw, 'text/html')
    const body = doc.body
    if (!body) throw new Error('章节内容为空')
    body
      .querySelectorAll('script,style,link,iframe,object,embed,form,input,button,video,audio,noscript')
      .forEach((node) => node.remove())

    const chapterDir = dirOf(path)
    let imageCount = 0
    for (const img of Array.from(body.querySelectorAll('img'))) {
      img.removeAttribute('srcset')
      if (imageCount >= MAX_CHAPTER_IMAGES) {
        img.removeAttribute('src')
        img.setAttribute('alt', img.getAttribute('alt') || '图片已省略')
        continue
      }
      const src = img.getAttribute('src') || ''
      if (src.startsWith('data:image/') && !src.startsWith('data:image/svg')) continue
      if (!src || src.startsWith('data:') || src.startsWith('blob:') || /^(https?:)?\/\//i.test(src)) {
        img.removeAttribute('src')
        img.setAttribute('alt', img.getAttribute('alt') || '站外图片已屏蔽')
        continue
      }
      const imagePath = resolveZipPath(chapterDir, src)
      const mime = safeImageMime(imagePath)
      const imageEntry = zip.file(imagePath)
      const size = imageEntry ? zipEntryUncompressedSize(imageEntry) : 0
      if (
        !mime ||
        !imageEntry ||
        size <= 0 ||
        size > MAX_IMAGE_BYTES ||
        extractedImageBytes + size > MAX_TOTAL_IMAGE_BYTES
      ) {
        img.removeAttribute('src')
        img.setAttribute('alt', img.getAttribute('alt') || '图片无法预览')
        continue
      }
      const base64 = await imageEntry.async('base64')
      if (token !== chapterToken) return
      extractedImageBytes += size
      imageCount += 1
      img.setAttribute('src', `data:${mime};base64,${base64}`)
    }

    for (const anchor of Array.from(body.querySelectorAll('a[href]'))) {
      const href = anchor.getAttribute('href') || ''
      if (/^https?:\/\//i.test(href)) {
        anchor.setAttribute('target', '_blank')
        anchor.setAttribute('rel', 'noopener noreferrer')
        continue
      }
      if (/^(mailto|tel):/i.test(href)) continue
      const targetIndex = chapterPaths.indexOf(resolveZipPath(chapterDir, href))
      if (targetIndex >= 0) {
        anchor.setAttribute('data-epub-index', String(targetIndex))
      }
      anchor.removeAttribute('href')
    }

    const heading = tocLabel(body.querySelector('h1,h2,h3')?.textContent || '')
    const chapter = chapters.value[index]
    if (heading && chapter && !chapter.fromToc) {
      chapter.label = heading
    }

    const safe = DOMPurify.sanitize(body.innerHTML, {
      USE_PROFILES: { html: true },
      FORBID_TAGS: [
        'style',
        'iframe',
        'object',
        'embed',
        'form',
        'meta',
        'base',
        'link',
        'input',
        'button',
        'video',
        'audio',
        'script',
      ],
      FORBID_ATTR: ['style', 'srcset', 'formaction', 'srcdoc'],
      ALLOW_DATA_ATTR: true,
      ADD_ATTR: ['target', 'data-epub-index'],
    }) as string
    if (token !== chapterToken) return
    if (chapterCache.size >= MAX_CACHED_CHAPTERS) chapterCache.clear()
    chapterCache.set(path, safe)
    chapterHtml.value = safe
  } catch (err) {
    if (token !== chapterToken) return
    chapterError.value = errorMessage(err, '章节读取失败，请重试或下载原书查看')
  } finally {
    if (token === chapterToken) {
      chapterLoading.value = false
    }
  }
  await nextTick()
  readerRef.value?.scrollTo({ top: 0 })
}

function onChapterSelect(event: Event) {
  const select = event.target as HTMLSelectElement | null
  if (!select) return
  const index = Number(select.value)
  if (Number.isInteger(index)) void openChapter(index)
}

function stepChapter(delta: number) {
  void openChapter(activeIndex.value + delta)
}

function changeFontSize(delta: number) {
  fontSize.value = Math.min(180, Math.max(80, fontSize.value + delta))
}

function onContentClick(event: MouseEvent) {
  const target = event.target
  if (!(target instanceof Element)) return
  const anchor = target.closest('a[data-epub-index]')
  if (!(anchor instanceof HTMLElement)) return
  const index = Number(anchor.dataset.epubIndex)
  if (Number.isInteger(index)) {
    event.preventDefault()
    void openChapter(index)
  }
}

watch(
  () => props.file.id,
  () => {
    void load()
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  requestToken += 1
  chapterToken += 1
  controller?.abort()
  zip = null
  chapterCache.clear()
  chapterPaths = []
})
</script>

<style scoped>
.epub-body {
  line-height: 1.78;
}
.epub-body :deep(img) {
  display: block;
  margin: 1em auto;
  max-height: 58vh;
}
.epub-body :deep(a[data-epub-index]) {
  cursor: pointer;
  color: var(--secondary);
  text-decoration: none;
}
.epub-body :deep(a[data-epub-index]:hover) {
  text-decoration: underline;
}
.epub-body :deep(blockquote) {
  margin-left: 0;
}
</style>



