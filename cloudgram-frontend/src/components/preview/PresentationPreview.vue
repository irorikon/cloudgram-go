<template>
  <div class="flex min-h-0 flex-col">
    <div
      v-if="loading"
      class="flex min-h-[420px] items-center justify-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] text-xs text-[var(--text-muted)]"
    >
      <LoaderCircle :size="16" class="animate-spin" />
      正在解析演示文稿…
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

    <div v-else-if="slides.length > 0 && currentSlide" class="flex min-h-0 flex-col gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-[11px] text-[var(--text-secondary)]">
          演示文稿 · {{ slides.length }} 页<span v-if="notice"> · {{ notice }}</span>
        </span>
      </div>

      <div class="flex min-h-[420px] flex-col gap-3 md:flex-row">
        <div class="flex shrink-0 gap-1 overflow-x-auto md:w-12 md:flex-col md:overflow-y-auto">
          <button
            v-for="(slide, index) in slides"
            :key="index"
            type="button"
            class="slide-thumb"
            :class="{ 'is-active': index === activeIndex }"
            :title="slide.title || `第 ${index + 1} 页`"
            @click="activeIndex = index"
          >
            {{ index + 1 }}
          </button>
        </div>

        <div class="min-h-0 flex-1 overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface)]">
          <div class="flex items-center justify-between gap-3 border-b border-[var(--border)] bg-[var(--surface-container)] px-4 py-2">
            <span class="text-[11px] text-[var(--text-muted)]">
              第 {{ activeIndex + 1 }} / {{ slides.length }} 页
            </span>
            <span class="truncate text-[11px] text-[var(--text-secondary)]">
              {{ currentSlide.title }}
            </span>
          </div>

          <div class="flex flex-col gap-4 px-5 py-5">
            <h3
              v-if="currentSlide.title"
              class="text-lg font-semibold leading-snug break-words text-[var(--text-primary)]"
            >
              {{ currentSlide.title }}
            </h3>

            <div v-if="currentSlide.lines.length > 0" class="flex flex-col gap-2">
              <p
                v-for="(line, lineIndex) in currentSlide.lines"
                :key="lineIndex"
                class="flex items-start gap-2 text-xs leading-relaxed break-words text-[var(--text-primary)]"
              >
                <span class="mt-1.5 h-1 w-1 shrink-0 rounded-full bg-[var(--primary)]" />
                <span class="min-w-0 flex-1 whitespace-pre-wrap">{{ line }}</span>
              </p>
            </div>

            <div v-if="currentSlide.tables.length > 0" class="flex flex-col gap-3">
              <div
                v-for="(table, tableIndex) in currentSlide.tables"
                :key="tableIndex"
                class="overflow-auto rounded-lg border border-[var(--border)]"
              >
                <table class="w-full border-collapse text-[11px]">
                  <tbody>
                    <tr v-for="(row, rowIndex) in table" :key="rowIndex">
                      <td
                        v-for="(cell, cellIndex) in row"
                        :key="cellIndex"
                        class="border border-[var(--border)] px-2.5 py-1.5 align-top whitespace-pre-wrap text-[var(--text-primary)]"
                      >
                        {{ cell }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>

            <div v-if="currentSlide.images.length > 0" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <img
                v-for="(image, imageIndex) in currentSlide.images"
                :key="imageIndex"
                :src="image"
                alt=""
                class="max-h-[360px] w-full rounded-md border border-[var(--border)] bg-[var(--surface-low)] object-contain"
              />
            </div>

            <p
              v-if="!currentSlide.title && currentSlide.lines.length === 0 && currentSlide.tables.length === 0 && currentSlide.images.length === 0"
              class="text-xs text-[var(--text-muted)]"
            >
              此页没有可提取的文本或位图内容（可能仅包含图表、形状或嵌入媒体）。
            </p>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { LoaderCircle, RefreshCw, TriangleAlert } from 'lucide-vue-next'
import JSZip from 'jszip'
import { fetchFileBlob } from '@/api/file'
import type { FileItem } from '@/types'
import {
  MAX_PRESENTATION_PREVIEW_BYTES,
  resolveZipPath,
  safeImageMime,
  zipEntryUncompressedSize,
} from '@/utils/preview'
import { errorMessage } from '@/utils/toast'
import { formatSize } from '@/utils/format'

interface SlidePreview {
  title: string
  lines: string[]
  tables: string[][][]
  images: string[]
}

const MAX_SLIDES = 200
const MAX_SLIDE_IMAGES = 12
const MAX_IMAGE_BYTES = 8 * 1024 * 1024
const MAX_TOTAL_IMAGE_BYTES = 40 * 1024 * 1024
const MAX_XML_BYTES = 5 * 1024 * 1024

const props = defineProps<{
  file: FileItem
}>()

const loading = ref(true)
const error = ref('')
const tooLarge = ref(false)
const slides = ref<SlidePreview[]>([])
const activeIndex = ref(0)
const notice = ref('')

let requestToken = 0
let controller: AbortController | null = null

const currentSlide = computed<SlidePreview | null>(() => slides.value[activeIndex.value] ?? null)

function elementsByLocalName(root: Document | Element, localName: string): Element[] {
  return Array.from(root.getElementsByTagName('*')).filter((el) => el.localName === localName)
}

function attributeByLocalName(el: Element, localName: string): string {
  const target = localName.toLowerCase()
  for (const attr of Array.from(el.attributes)) {
    if (attr.localName.toLowerCase() === target) {
      return attr.value
    }
  }
  return ''
}

function paragraphLines(root: Document | Element): string[] {
  return elementsByLocalName(root, 'p')
    .map((paragraph) =>
      elementsByLocalName(paragraph, 't')
        .map((node) => node.textContent ?? '')
        .join('')
        .replace(/\u00a0/g, ' ')
        .trim()
    )
    .filter(Boolean)
}

function relationshipsPathFor(partPath: string): string {
  const slash = partPath.lastIndexOf('/')
  const dir = slash >= 0 ? partPath.slice(0, slash) : ''
  const name = slash >= 0 ? partPath.slice(slash + 1) : partPath
  return `${dir ? `${dir}/` : ''}_rels/${name}.rels`
}

function parseRelationships(doc: Document | null): Map<string, { target: string; type: string }> {
  const map = new Map<string, { target: string; type: string }>()
  if (!doc) return map
  for (const rel of elementsByLocalName(doc, 'Relationship')) {
    const id = rel.getAttribute('Id') || attributeByLocalName(rel, 'id')
    const target = rel.getAttribute('Target') || ''
    const type = rel.getAttribute('Type') || ''
    if (id && target) {
      map.set(id, { target, type })
    }
  }
  return map
}

async function load() {
  const token = ++requestToken
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  error.value = ''
  tooLarge.value = false
  notice.value = ''
  slides.value = []
  activeIndex.value = 0

  if ((props.file.size || 0) > MAX_PRESENTATION_PREVIEW_BYTES) {
    loading.value = false
    tooLarge.value = true
    error.value = `文件大小超过 ${formatSize(MAX_PRESENTATION_PREVIEW_BYTES)}，已跳过在线解析，请下载后查看。`
    return
  }

  try {
    const blob = await fetchFileBlob(props.file.id, { signal: controller.signal })
    if (token !== requestToken) return
    const buffer = await blob.arrayBuffer()
    if (token !== requestToken) return
    const zip = await JSZip.loadAsync(buffer)
    if (token !== requestToken) return

    const readXml = async (path: string): Promise<Document | null> => {
      const entry = zip.file(path)
      if (!entry || zipEntryUncompressedSize(entry) > MAX_XML_BYTES) return null
      const text = await entry.async('string')
      return new DOMParser().parseFromString(text, 'application/xml')
    }

    const rootRels = parseRelationships(await readXml('_rels/.rels'))
    let presentationPath = 'ppt/presentation.xml'
    for (const rel of rootRels.values()) {
      if (rel.type.endsWith('/officeDocument')) {
        presentationPath = resolveZipPath('', rel.target)
        break
      }
    }

    const presentationDoc = await readXml(presentationPath)
    const slidePaths: string[] = []
    if (presentationDoc) {
      const presDir = presentationPath.includes('/')
        ? presentationPath.slice(0, presentationPath.lastIndexOf('/'))
        : ''
      const presRels = parseRelationships(await readXml(relationshipsPathFor(presentationPath)))
      for (const node of elementsByLocalName(presentationDoc, 'sldId')) {
        const ridAttr = Array.from(node.attributes).find(
          (attr) =>
            attr.name.toLowerCase() === 'r:id' ||
            (attr.localName === 'id' && (attr.namespaceURI || '').includes('relationships'))
        )
        const rel = ridAttr ? presRels.get(ridAttr.value) : undefined
        if (!rel) continue
        const path = resolveZipPath(presDir, rel.target)
        if (zip.file(path)) slidePaths.push(path)
      }
    }

    if (slidePaths.length === 0) {
      const fallback = Object.keys(zip.files)
        .filter((path) => /^ppt\/slides\/slide\d+\.xml$/.test(path))
        .sort((a, b) => {
          const na = Number(/(\d+)\.xml$/.exec(a)?.[1] ?? 0)
          const nb = Number(/(\d+)\.xml$/.exec(b)?.[1] ?? 0)
          return na - nb
        })
      slidePaths.push(...fallback)
    }

    if (slidePaths.length > MAX_SLIDES) {
      notice.value = `仅预览前 ${MAX_SLIDES} 页`
    }

    const result: SlidePreview[] = []
    const imageCache = new Map<string, string | null>()
    let totalImageBytes = 0

    for (const slidePath of slidePaths.slice(0, MAX_SLIDES)) {
      if (token !== requestToken) return
      const slideDoc = await readXml(slidePath)
      if (!slideDoc) continue

      let title = ''
      const lines: string[] = []
      for (const shape of elementsByLocalName(slideDoc, 'sp')) {
        const placeholder = elementsByLocalName(shape, 'ph')[0]
        const placeholderType = placeholder ? attributeByLocalName(placeholder, 'type').toLowerCase() : ''
        const paragraphs = paragraphLines(shape)
        if (placeholderType === 'title' || placeholderType === 'ctrtitle') {
          if (!title && paragraphs.length > 0) title = paragraphs.join(' ')
          continue
        }
        lines.push(...paragraphs)
      }

      const tables: string[][][] = []
      for (const table of elementsByLocalName(slideDoc, 'tbl')) {
        const rows = elementsByLocalName(table, 'tr').map((row) =>
          elementsByLocalName(row, 'tc').map((cell) => paragraphLines(cell).join('\n'))
        )
        if (rows.length > 0) tables.push(rows)
      }

      const images: string[] = []
      const slideDir = slidePath.includes('/') ? slidePath.slice(0, slidePath.lastIndexOf('/')) : ''
      const slideRels = parseRelationships(await readXml(relationshipsPathFor(slidePath)))
      for (const rel of slideRels.values()) {
        if (!rel.type.endsWith('/image') || images.length >= MAX_SLIDE_IMAGES) continue
        const imagePath = resolveZipPath(slideDir, rel.target)
        const cached = imageCache.get(imagePath)
        if (cached !== undefined) {
          if (cached) images.push(cached)
          continue
        }
        const entry = zip.file(imagePath)
        const mime = safeImageMime(imagePath)
        const size = entry ? zipEntryUncompressedSize(entry) : 0
        if (
          !entry ||
          !mime ||
          size <= 0 ||
          size > MAX_IMAGE_BYTES ||
          totalImageBytes + size > MAX_TOTAL_IMAGE_BYTES
        ) {
          imageCache.set(imagePath, null)
          continue
        }
        const base64 = await entry.async('base64')
        if (token !== requestToken) return
        const dataUrl = `data:${mime};base64,${base64}`
        totalImageBytes += size
        imageCache.set(imagePath, dataUrl)
        images.push(dataUrl)
      }

      result.push({ title, lines, tables, images })
    }

    if (result.length === 0) {
      throw new Error('演示文稿中没有可读取的幻灯片内容')
    }
    slides.value = result
    activeIndex.value = 0
  } catch (err) {
    if (token !== requestToken) return
    error.value = errorMessage(err, '演示文稿解析失败，请下载后查看')
  } finally {
    if (token === requestToken) {
      loading.value = false
    }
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
  controller?.abort()
})
</script>

<style scoped>
.slide-thumb {
  height: 30px;
  min-width: 30px;
  flex-shrink: 0;
  cursor: pointer;
  border: 1px solid var(--border);
  border-radius: 5px;
  background: var(--surface-container);
  padding: 0 6px;
  font-family: var(--font-mono);
  font-size: 10px;
  color: var(--text-secondary);
  transition:
    color 0.15s,
    border-color 0.15s,
    background-color 0.15s;
}
.slide-thumb:hover {
  color: var(--text-primary);
  border-color: var(--border-subtle);
}
.slide-thumb.is-active {
  border-color: var(--primary);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  color: var(--primary);
}
</style>



