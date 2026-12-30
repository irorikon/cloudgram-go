<template>
  <BaseModal
    v-model="open"
    :title="file?.name || '文件预览'"
    :subtitle="subtitle"
    size="auto"
  >
    <div class="flex min-h-[220px] flex-col" :class="contentWidthClass">
      <div
        v-if="loading"
        class="flex flex-1 items-center justify-center gap-2 py-16 text-xs text-[var(--text-muted)]"
      >
        <LoaderCircle :size="16" class="animate-spin" />
        正在加载内容…
      </div>

      <div
        v-else-if="error"
        class="flex flex-1 flex-col items-center justify-center gap-3 py-14 text-center"
      >
        <TriangleAlert :size="26" class="text-[var(--danger)]" />
        <p class="max-w-sm text-xs break-words text-[var(--danger)]">{{ error }}</p>
        <div class="flex items-center gap-2">
          <button v-if="kind !== 'none'" type="button" class="btn-secondary" @click="load">
            <RefreshCw :size="13" />
            重试
          </button>
          <button v-if="file" type="button" class="btn-primary" @click="downloadFile(file)">
            <Download :size="13" />
            下载文件
          </button>
        </div>
      </div>

      <img
        v-else-if="kind === 'image' && streamSrc"
        :src="streamSrc"
        :alt="file?.name"
        class="mx-auto max-h-[72vh] w-auto max-w-full rounded-lg object-contain"
      />

      <div
        v-else-if="kind === 'video' && streamSrc"
        class="flex w-full flex-col items-center justify-center"
      >
        <div
          v-if="videoFailed"
          class="flex flex-col items-center gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-6 py-12 text-center"
        >
          <TriangleAlert :size="26" class="text-[var(--warning)]" />
          <p class="max-w-sm text-xs break-words text-[var(--text-secondary)]">
            视频无法播放：可能是格式或编码不受浏览器支持、登录已过期，或文件分片缺失。可以重试，或下载后使用本地播放器观看。
          </p>
          <p v-if="videoErrorDetail" class="text-[11px] text-[var(--text-muted)]">
            {{ videoErrorDetail }}
          </p>
          <p v-if="videoErrorHint" class="max-w-sm text-[11px] break-words text-[var(--warning)]">
            {{ videoErrorHint }}
          </p>
          <div class="flex items-center gap-2">
            <button type="button" class="btn-secondary" @click="retryVideo">
              <RefreshCw :size="13" />
              重试
            </button>
            <button v-if="file" type="button" class="btn-primary" @click="downloadFile(file)">
              <Download :size="13" />
              下载视频
            </button>
          </div>
        </div>

        <div
          v-else
          class="relative w-full overflow-hidden rounded-lg bg-black"
          :class="videoReady ? '' : 'aspect-video max-h-[72vh]'"
        >
          <video
            ref="videoRef"
            :src="videoSrc"
            class="bg-black object-contain transition-opacity duration-200"
            :class="videoReady ? 'max-h-[72vh] w-full rounded-lg' : 'pointer-events-none h-full w-full opacity-0'"
            controls
            preload="metadata"
            playsinline
            @loadedmetadata="onVideoReady"
            @error="onVideoError"
          />
          <div
            v-if="!videoReady"
            class="pointer-events-none absolute inset-0 flex items-center justify-center gap-2 bg-black/55 text-xs text-white"
          >
            <LoaderCircle :size="16" class="animate-spin" />
            正在加载视频…
          </div>
        </div>
      </div>

      <div
        v-else-if="kind === 'audio' && streamSrc"
        class="flex flex-col items-center gap-4 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-4 py-10"
      >
        <AudioLines :size="34" class="text-[var(--primary)]" />
        <p class="max-w-full truncate text-xs text-[var(--text-secondary)]">{{ file?.name }}</p>
        <audio :src="streamSrc" class="w-full max-w-md" controls preload="metadata" />
      </div>

      <iframe
        v-else-if="kind === 'pdf' && streamSrc"
        :src="streamSrc"
        :title="file?.name"
        class="h-[72vh] w-full rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
      />

      <MarkdownPreview
        v-else-if="kind === 'markdown'"
        :content="textContent"
        :file-name="file?.name"
      />

      <JsonPreview
        v-else-if="kind === 'json'"
        :content="textContent"
        :file-name="file?.name"
      />

      <CsvPreview
        v-else-if="kind === 'csv'"
        :content="textContent"
        :file-name="file?.name"
      />

      <SubtitlePreview
        v-else-if="kind === 'subtitle'"
        :content="textContent"
        :file-name="file?.name"
      />

      <CodePreview
        v-else-if="kind === 'code' || kind === 'text'"
        :content="textContent"
        :file-name="file?.name"
        :plain="kind === 'text'"
      />

      <DocxPreview v-else-if="file && kind === 'docx'" :file="file" />
      <SpreadsheetPreview v-else-if="file && kind === 'spreadsheet'" :file="file" />
      <PresentationPreview v-else-if="file && kind === 'presentation'" :file="file" />
      <FontPreview v-else-if="file && kind === 'font'" :file="file" />
      <EpubPreview v-else-if="file && kind === 'epub'" :file="file" />

      <p v-if="truncated" class="mt-2 text-[11px] text-[var(--warning)]">
        内容较长，仅预览了前 {{ formatSize(MAX_TEXT_PREVIEW_BYTES) }}，完整内容请下载查看。
      </p>
    </div>

    <template #footer>
      <div class="mr-auto min-w-0 truncate text-[11px] text-[var(--text-muted)]">
        {{ footerInfo }}
      </div>
      <a
        v-if="file && isStreamable"
        :href="streamSrc"
        target="_blank"
        rel="noopener"
        class="btn-secondary"
      >
        <ExternalLink :size="13" />
        新标签页打开
      </a>
      <button v-if="file" type="button" class="btn-primary" @click="downloadFile(file)">
        <Download :size="13" />
        下载
      </button>
      <button type="button" class="btn-secondary" @click="open = false">关闭</button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  AudioLines,
  Download,
  ExternalLink,
  LoaderCircle,
  RefreshCw,
  TriangleAlert,
} from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import CodePreview from '@/components/preview/CodePreview.vue'
import CsvPreview from '@/components/preview/CsvPreview.vue'
import DocxPreview from '@/components/preview/DocxPreview.vue'
import EpubPreview from '@/components/preview/EpubPreview.vue'
import FontPreview from '@/components/preview/FontPreview.vue'
import JsonPreview from '@/components/preview/JsonPreview.vue'
import MarkdownPreview from '@/components/preview/MarkdownPreview.vue'
import PresentationPreview from '@/components/preview/PresentationPreview.vue'
import SpreadsheetPreview from '@/components/preview/SpreadsheetPreview.vue'
import SubtitlePreview from '@/components/preview/SubtitlePreview.vue'
import { fetchFileText } from '@/api/file'
import type { FileItem } from '@/types'
import { downloadFile, streamUrl } from '@/utils/download'
import { resolveFileKind, type PreviewKind } from '@/utils/fileType'
import { formatDate, formatSize } from '@/utils/format'
import { MAX_TEXT_PREVIEW_BYTES } from '@/utils/preview'
import { errorMessage } from '@/utils/toast'

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  file: FileItem | null
}>()

const loading = ref(false)
const error = ref('')
const textContent = ref('')

let requestToken = 0

const kind = computed<PreviewKind>(() => {
  const file = props.file
  if (!file) {
    return 'none'
  }
  return resolveFileKind(file.is_dir, file.name, file.mime_type).preview
})

const TEXT_PREVIEW_KINDS: PreviewKind[] = [
  'markdown',
  'json',
  'csv',
  'subtitle',
  'code',
  'text',
]

const isTextLike = computed(() => TEXT_PREVIEW_KINDS.includes(kind.value))

const isStreamable = computed(
  () => kind.value === 'image' || kind.value === 'video' || kind.value === 'audio' || kind.value === 'pdf'
)

/**
 * 预览框宽度随内容自适应：图片 / 音频 / 不支持提示按内容收缩，
 * 复杂预览保留一个响应式最小宽度，内容更宽时仍可在最大宽度内继续撑开。
 */
const CONTENT_MIN_WIDTH: Partial<Record<PreviewKind, string>> = {
  markdown: 'min-w-[min(42rem,calc(94vw-2rem))]',
  json: 'min-w-[min(40rem,calc(94vw-2rem))]',
  csv: 'min-w-[min(42rem,calc(94vw-2rem))]',
  subtitle: 'min-w-[min(42rem,calc(94vw-2rem))]',
  code: 'min-w-[min(42rem,calc(94vw-2rem))]',
  text: 'min-w-[min(42rem,calc(94vw-2rem))]',
  video: 'min-w-[min(56rem,calc(94vw-2rem))]',
  pdf: 'min-w-[min(56rem,calc(94vw-2rem))]',
  docx: 'min-w-[min(56rem,calc(94vw-2rem))]',
  spreadsheet: 'min-w-[min(56rem,calc(94vw-2rem))]',
  presentation: 'min-w-[min(56rem,calc(94vw-2rem))]',
  epub: 'min-w-[min(42rem,calc(94vw-2rem))]',
  font: 'min-w-[min(42rem,calc(94vw-2rem))]',
}

const contentWidthClass = computed(() => (error.value ? '' : (CONTENT_MIN_WIDTH[kind.value] ?? '')))

const streamSrc = computed(() => (props.file ? streamUrl(props.file.id) : ''))

const videoFailed = ref(false)
const videoReady = ref(false)
const videoAttempt = ref(0)
const videoRef = ref<HTMLVideoElement | null>(null)
const videoErrorDetail = ref('')
const videoErrorHint = ref('')

/** HTMLMediaElement.error.code 对应的原因说明，便于排查无法播放的具体原因 */
const MEDIA_ERROR_REASONS: Record<number, string> = {
  1: '加载被中止',
  2: '网络错误，视频流读取中断',
  3: '视频解码失败，当前浏览器可能不支持该视频编码',
  4: '视频地址不可用，可能是格式不受支持、登录已过期或文件分片缺失',
}

/** 重试时加一个参数避免复用失败的同一条请求缓存 */
const videoSrc = computed(() => {
  const src = streamSrc.value
  if (!src || videoAttempt.value === 0) {
    return src
  }
  return `${src}${src.includes('?') ? '&' : '?'}_r=${videoAttempt.value}`
})

function resetVideoState() {
  videoFailed.value = false
  videoReady.value = false
  videoErrorDetail.value = ''
  videoErrorHint.value = ''
}

function onVideoReady() {
  videoReady.value = true
}

/** 探测当前浏览器环境对这些常见编码的支持情况（结果同时用于提示与排障日志） */
function codecSupportSummary(): string {
  const probe = document.createElement('video')
  const checks: Array<[string, string]> = [
    ['AV1', 'video/mp4; codecs="av01.0.05M.08"'],
    ['H264', 'video/mp4; codecs="avc1.42E01E"'],
    ['AAC', 'audio/mp4; codecs="mp4a.40.2"'],
    ['Opus', 'audio/webm; codecs="opus"'],
  ]
  return checks.map(([label, type]) => `${label}:${probe.canPlayType(type) || 'no'}`).join(',')
}

/** 播放失败后探测一次接口响应，把 HTTP 状态补充进提示，便于区分 401/502/格式问题 */
async function diagnoseVideoFailure(url: string, mediaError: MediaError | null) {
  try {
    const diagUrl = new URL(url, window.location.href)
    diagUrl.searchParams.set('_diag', codecSupportSummary())
    const resp = await fetch(diagUrl.toString(), { headers: { Range: 'bytes=0-0' } })
    const contentType = resp.headers.get('content-type') || '未知类型'
    const statusNote = `接口响应 ${resp.status} ${contentType.split(';')[0]}`
    videoErrorDetail.value = videoErrorDetail.value ? `${videoErrorDetail.value}；${statusNote}` : statusNote
    void resp.body?.cancel().catch(() => {})
  } catch (err) {
    const note = `接口无法访问：${errorMessage(err)}`
    videoErrorDetail.value = videoErrorDetail.value ? `${videoErrorDetail.value}；${note}` : note
  }
  if (mediaError) {
    console.error('视频播放失败', { url, code: mediaError.code, message: mediaError.message })
  }
}

function onVideoError() {
  videoFailed.value = true
  videoReady.value = false
  const mediaError = videoRef.value?.error ?? null
  const url = videoRef.value?.currentSrc || videoSrc.value
  if (mediaError) {
    const reason = MEDIA_ERROR_REASONS[mediaError.code] ?? '未知错误'
    videoErrorDetail.value = `${reason}（错误码 ${mediaError.code}）`
  } else {
    videoErrorDetail.value = ''
  }
  if (typeof navigator !== 'undefined' && /Electron|\bCode\//.test(navigator.userAgent)) {
    videoErrorHint.value =
      '检测到当前是 VS Code / Electron 内置浏览器（Simple Browser），它的音视频解码能力有限（可能不支持 AAC 音轨或 AV1 编码）。请在 Chrome / Edge / Safari 中打开本页面预览。'
  } else {
    videoErrorHint.value = ''
  }
  void diagnoseVideoFailure(url, mediaError)
}

function retryVideo() {
  resetVideoState()
  videoAttempt.value += 1
}

const truncated = computed(
  () => isTextLike.value && (props.file?.size ?? 0) > MAX_TEXT_PREVIEW_BYTES
)

const subtitle = computed(() => {
  const file = props.file
  if (!file) {
    return ''
  }
  return `${resolveFileKind(file.is_dir, file.name, file.mime_type).label} · ${formatSize(file.size)}`
})

const footerInfo = computed(() => {
  const file = props.file
  if (!file) {
    return ''
  }
  return `大小 ${formatSize(file.size)} · 修改于 ${formatDate(file.UpdatedAt || file.CreatedAt)}`
})



async function load() {
  const file = props.file
  error.value = ''
  if (!file) {
    return
  }

  // 二进制内容由对应预览组件按需读取并解析
  if (!isTextLike.value) {
    textContent.value = ''
    loading.value = false
    return
  }

  const token = ++requestToken
  loading.value = true
  textContent.value = ''
  try {
    const content = await fetchFileText(file.id, MAX_TEXT_PREVIEW_BYTES)
    if (token !== requestToken) {
      return
    }
    textContent.value = typeof content === 'string' ? content : ''
  } catch (err) {
    if (token !== requestToken) {
      return
    }
    error.value = errorMessage(err, '读取文件内容失败')
  } finally {
    if (token === requestToken) {
      loading.value = false
    }
  }
}

watch(
  [open, () => props.file?.id],
  ([visible]) => {
    resetVideoState()
    videoAttempt.value = 0
    if (!visible) {
      requestToken += 1
      loading.value = false
      error.value = ''
      textContent.value = ''
      return
    }
    error.value = ''
    textContent.value = ''
    if (kind.value === 'none') {
      requestToken += 1
      loading.value = false
      error.value = '该文件类型暂不支持在线预览，请下载后查看'
      return
    }
    if (isTextLike.value) {
      void load()
      return
    }
    requestToken += 1
    loading.value = false
  }
)

</script>
