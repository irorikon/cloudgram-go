<template>
  <Teleport to="body">
    <Transition name="viewer">
      <div
        v-if="open"
        ref="rootRef"
        class="fixed inset-0 z-[90] flex flex-col bg-black/95 select-none backdrop-blur-sm"
        role="dialog"
        aria-modal="true"
        :aria-label="`图片预览：${currentFile?.name ?? ''}`"
      >
        <!-- 顶部信息与工具栏 -->
        <header class="flex shrink-0 flex-col gap-2 px-3 py-2 sm:flex-row sm:items-center sm:gap-3 sm:px-4">
          <div class="min-w-0 flex-1">
            <p class="truncate text-xs font-medium text-white/90" :title="currentFile?.name">
              {{ currentFile?.name ?? '图片预览' }}
            </p>
            <p class="mt-0.5 truncate text-[11px] text-white/55 tabular-nums">
              <span>{{ counterText }}</span>
              <template v-if="currentFile"> · {{ formatSize(currentFile.size) }}</template>
              <template v-if="natural.w > 0"> · {{ natural.w }} × {{ natural.h }} 像素</template>
            </p>
          </div>

          <div class="flex max-w-full shrink-0 items-center gap-0.5 overflow-x-auto max-sm:justify-center">
            <button
              type="button"
              :class="TOOL_BTN"
              title="缩小 (-)"
              :disabled="phase !== 'ready' || zoom <= MIN_ZOOM"
              @click="zoomOut"
            >
              <ZoomOut :size="16" />
            </button>
            <button
              type="button"
              :class="[TOOL_BTN, 'w-14 text-[11px] tabular-nums']"
              title="还原缩放与旋转 (0)"
              :disabled="phase !== 'ready'"
              @click="resetView"
            >
              {{ zoomLabel }}
            </button>
            <button
              type="button"
              :class="TOOL_BTN"
              title="放大 (+)"
              :disabled="phase !== 'ready' || zoom >= MAX_ZOOM"
              @click="zoomIn"
            >
              <ZoomIn :size="16" />
            </button>

            <span class="mx-1 h-4 w-px shrink-0 bg-white/15" />

            <button type="button" :class="TOOL_BTN" title="向左旋转 (Shift + R)" @click="rotate(-90)">
              <RotateCcw :size="16" />
            </button>
            <button type="button" :class="TOOL_BTN" title="向右旋转 (R)" @click="rotate(90)">
              <RotateCw :size="16" />
            </button>

            <span class="mx-1 h-4 w-px shrink-0 bg-white/15" />

            <button
              type="button"
              :class="TOOL_BTN"
              :title="isFullscreen ? '退出全屏 (F)' : '全屏查看 (F)'"
              @click="toggleFullscreen"
            >
              <Minimize v-if="isFullscreen" :size="16" />
              <Maximize v-else :size="16" />
            </button>
            <a
              v-if="currentFile"
              :class="TOOL_BTN"
              :href="src"
              target="_blank"
              rel="noopener"
              title="在新标签页打开原图"
              @click.stop
            >
              <ExternalLink :size="16" />
            </a>
            <button
              v-if="currentFile"
              type="button"
              :class="TOOL_BTN"
              title="下载原图"
              @click.stop="downloadFile(currentFile)"
            >
              <Download :size="16" />
            </button>

            <span class="mx-1 h-4 w-px shrink-0 bg-white/15" />

            <button type="button" :class="TOOL_BTN" title="关闭 (Esc)" @click="open = false">
              <X :size="18" />
            </button>
          </div>
        </header>

        <!-- 图片舞台：滚轮缩放、拖动平移、双击放大、滑动切换 -->
        <div
          ref="stageRef"
          class="relative flex min-h-0 flex-1 touch-none items-center justify-center overflow-hidden"
          @wheel.prevent="onWheel"
          @dblclick="onDoubleClick"
          @pointerdown="onPointerDown"
          @pointermove="onPointerMove"
          @pointerup="onPointerUp"
          @pointercancel="onPointerUp"
        >
          <button
            type="button"
            class="absolute top-1/2 left-2 z-10 flex h-10 w-10 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full bg-black/55 text-white/85 transition-colors hover:bg-black/75 hover:text-white disabled:cursor-not-allowed disabled:opacity-20 disabled:hover:bg-black/55 sm:left-3 sm:h-11 sm:w-11"
            title="上一张 (←)"
            aria-label="上一张"
            :disabled="currentIndex <= 0"
            @click="step(-1)"
          >
            <ChevronLeft :size="22" />
          </button>

          <button
            type="button"
            class="absolute top-1/2 right-2 z-10 flex h-10 w-10 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full bg-black/55 text-white/85 transition-colors hover:bg-black/75 hover:text-white disabled:cursor-not-allowed disabled:opacity-20 disabled:hover:bg-black/55 sm:right-3 sm:h-11 sm:w-11"
            title="下一张 (→)"
            aria-label="下一张"
            :disabled="currentIndex >= files.length - 1"
            @click="step(1)"
          >
            <ChevronRight :size="22" />
          </button>

          <div
            v-if="phase === 'loading'"
            class="pointer-events-none absolute flex items-center gap-2 text-xs text-white/70"
          >
            <LoaderCircle :size="18" class="animate-spin" />
            正在加载图片…
          </div>

          <div
            v-else-if="phase === 'error'"
            class="flex max-w-sm flex-col items-center gap-3 px-12 text-center sm:px-6"
          >
            <TriangleAlert :size="28" class="text-[var(--warning)]" />
            <p class="text-xs break-words text-white/80">
              {{ currentFile ? '图片加载失败：可能是网络中断、登录已过期或文件分片缺失。' : '没有可预览的图片' }}
            </p>
            <div v-if="currentFile" class="flex items-center gap-2">
              <button type="button" class="btn-secondary" @click="retry">
                <RefreshCw :size="13" />
                重试
              </button>
              <button type="button" class="btn-primary" @click="downloadFile(currentFile)">
                <Download :size="13" />
                下载原图
              </button>
            </div>
          </div>

          <img
            v-show="phase !== 'error'"
            ref="imgRef"
            :src="src"
            :alt="currentFile?.name || '图片'"
            class="pointer-events-none absolute top-1/2 left-1/2 max-w-none origin-center transition-opacity duration-150 select-none"
            :class="[
              phase === 'ready' ? 'opacity-100' : 'opacity-0',
              dragging ? 'cursor-grabbing' : zoom > MIN_ZOOM ? 'cursor-grab' : 'cursor-default',
            ]"
            :style="imgStyle"
            draggable="false"
            @load="onImgLoad"
            @error="onImgError"
          />
        </div>

        <!-- 操作提示 -->
        <footer
          class="hidden shrink-0 items-center justify-center gap-3 px-4 py-2 text-[11px] text-white/40 sm:flex"
        >
          <span>← / → 切换</span>
          <span class="text-white/15">·</span>
          <span>滚轮或 + / - 缩放</span>
          <span class="text-white/15">·</span>
          <span>双击放大</span>
          <span class="text-white/15">·</span>
          <span>拖动平移</span>
          <span class="text-white/15">·</span>
          <span>R 旋转</span>
          <span class="text-white/15">·</span>
          <span>F 全屏</span>
          <span class="text-white/15">·</span>
          <span>Esc 关闭</span>
        </footer>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">

import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  ChevronLeft,
  ChevronRight,
  Download,
  ExternalLink,
  LoaderCircle,
  Maximize,
  Minimize,
  RefreshCw,
  RotateCcw,
  RotateCw,
  TriangleAlert,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-vue-next'
import type { FileItem } from '@/types'
import { downloadFile, streamUrl } from '@/utils/download'
import { formatSize } from '@/utils/format'

/** 缩放范围：1 = 适应窗口，8 = 最多放大到适应窗口的 8 倍 */
const MIN_ZOOM = 1
const MAX_ZOOM = 8
const ZOOM_STEP = 1.25
const DOUBLE_CLICK_ZOOM = 2.5
/** 触摸滑动超过该像素距离切换上一张 / 下一张 */
const SWIPE_THRESHOLD = 60
/** 移动小于该像素距离视为点击而非拖动 */
const DRAG_THRESHOLD = 4

/** 工具栏按钮通用样式 */
const TOOL_BTN =
  'inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-md text-white/75 transition-colors hover:bg-white/10 hover:text-white disabled:cursor-not-allowed disabled:opacity-30'

const open = defineModel<boolean>({ required: true })

const props = withDefaults(
  defineProps<{
    /** 当前目录下可预览的图片列表（顺序与文件列表一致） */
    files: FileItem[]
    /** 打开时定位到的图片 ID */
    startId?: string | null
  }>(),
  {
    startId: null,
  }
)

const rootRef = ref<HTMLElement | null>(null)
const stageRef = ref<HTMLElement | null>(null)
const imgRef = ref<HTMLImageElement | null>(null)

const currentId = ref<string | null>(null)
const phase = ref<'loading' | 'ready' | 'error'>('loading')
const attempt = ref(0)

/** 图片原始像素尺寸 */
const natural = ref({ w: 0, h: 0 })
/** 舞台（可视区域）尺寸 */
const stage = ref({ w: 0, h: 0 })
/** 相对「适应窗口」的缩放倍数，1 表示整张图完整显示 */
const zoom = ref(1)
/** 旋转角度（顺时针，0 / 90 / 180 / 270） */
const rotation = ref(0)
/** 放大后的平移偏移（屏幕像素） */
const offset = ref({ x: 0, y: 0 })
const dragging = ref(false)
const isFullscreen = ref(false)

const currentIndex = computed(() => {
  const list = props.files
  if (list.length === 0) {
    return -1
  }
  const index = list.findIndex((file) => file.id === currentId.value)
  return index === -1 ? 0 : index
})

const currentFile = computed(() => props.files[currentIndex.value] ?? null)

const baseSrc = computed(() => (currentFile.value ? streamUrl(currentFile.value.id) : ''))

/** 重试时附加参数，避免复用失败的同一条请求缓存 */
const src = computed(() => {
  const url = baseSrc.value
  if (!url || attempt.value === 0) {
    return url
  }
  return `${url}${url.includes('?') ? '&' : '?'}_r=${attempt.value}`
})

const counterText = computed(() =>
  currentIndex.value >= 0 ? `${currentIndex.value + 1} / ${props.files.length}` : ''
)

/** 把图片完整放进舞台所需的比例（旋转 90°/270° 时宽高互换），小图不放大 */
const fitScale = computed(() => {
  const { w: sw, h: sh } = stage.value
  const { w: nw, h: nh } = natural.value
  if (!sw || !sh || !nw || !nh) {
    return 1
  }
  const sideways = Math.abs(rotation.value % 180) === 90
  const displayW = sideways ? nh : nw
  const displayH = sideways ? nw : nh
  return Math.min(sw / displayW, sh / displayH, 1)
})

/** 实际渲染比例（相对图片原始像素） */
const viewScale = computed(() => fitScale.value * zoom.value)

const zoomLabel = computed(() =>
  natural.value.w > 0 ? `${Math.round(viewScale.value * 100)}%` : '—'
)

/** 图片当前在屏幕上的显示尺寸 */
const displaySize = computed(() => {
  const { w: nw, h: nh } = natural.value
  const sideways = Math.abs(rotation.value % 180) === 90
  const scale = viewScale.value
  return {
    w: (sideways ? nh : nw) * scale,
    h: (sideways ? nw : nh) * scale,
  }
})

const imgStyle = computed<Record<string, string>>(() => {
  const width = natural.value.w > 0 ? natural.value.w : 1
  const height = natural.value.h > 0 ? natural.value.h : 1
  return {
    width: `${width}px`,
    height: `${height}px`,
    transform: `translate(-50%, -50%) translate(${offset.value.x}px, ${offset.value.y}px) rotate(${rotation.value}deg) scale(${viewScale.value})`,
  }
})

/** 放大后允许平移，但始终保证图片不会完全移出视野 */
function clampOffset(x: number, y: number) {
  const maxX = Math.max(0, (displaySize.value.w - stage.value.w) / 2)
  const maxY = Math.max(0, (displaySize.value.h - stage.value.h) / 2)
  return {
    x: Math.min(maxX, Math.max(-maxX, x)),
    y: Math.min(maxY, Math.max(-maxY, y)),
  }
}

/** 以指定屏幕坐标为锚点缩放（锚点下的图片区域保持不动），未指定时以中心为锚点 */
function zoomAt(next: number, clientX?: number, clientY?: number) {
  const clamped = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, next))
  const prev = zoom.value
  if (Math.abs(clamped - prev) < 0.0001) {
    return
  }
  let x = offset.value.x
  let y = offset.value.y
  if (
    clientX !== undefined &&
    clientY !== undefined &&
    rotation.value % 360 === 0 &&
    stageRef.value
  ) {
    const rect = stageRef.value.getBoundingClientRect()
    const pointX = clientX - (rect.left + rect.width / 2)
    const pointY = clientY - (rect.top + rect.height / 2)
    const ratio = clamped / prev
    x = pointX - (pointX - x) * ratio
    y = pointY - (pointY - y) * ratio
  }
  zoom.value = clamped
  offset.value = clampOffset(x, y)
}

function zoomIn() {
  zoomAt(zoom.value * ZOOM_STEP)
}

function zoomOut() {
  zoomAt(zoom.value / ZOOM_STEP)
}

/** 还原缩放、旋转与位置 */
function resetView() {
  zoom.value = MIN_ZOOM
  rotation.value = 0
  offset.value = { x: 0, y: 0 }
}

function rotate(delta: number) {
  if (phase.value !== 'ready') {
    return
  }
  rotation.value = (rotation.value + delta + 360) % 360
  // 旋转后重新计算适配比例并居中显示
  offset.value = { x: 0, y: 0 }
}

function onImgLoad() {
  const img = imgRef.value
  const width = img?.naturalWidth ?? 0
  const height = img?.naturalHeight ?? 0
  // 没有固有尺寸的 SVG 给出兜底比例，避免尺寸为 0 时无法显示
  natural.value = width > 0 && height > 0 ? { w: width, h: height } : { w: 600, h: 400 }
  phase.value = 'ready'
}

function onImgError() {
  phase.value = 'error'
}

function retry() {
  if (!currentFile.value) {
    return
  }
  natural.value = { w: 0, h: 0 }
  phase.value = 'loading'
  attempt.value += 1
}

function stepTo(index: number) {
  const target = props.files[index]
  if (!target || target.id === currentId.value) {
    return
  }
  currentId.value = target.id
}

function step(delta: number) {
  stepTo(currentIndex.value + delta)
}

/** 预加载相邻图片，切换时更顺滑 */
function preloadNeighbors() {
  const index = currentIndex.value
  if (index < 0) {
    return
  }
  for (const delta of [-1, 1]) {
    const neighbor = props.files[index + delta]
    if (!neighbor) {
      continue
    }
    const image = new Image()
    image.decoding = 'async'
    image.src = streamUrl(neighbor.id)
  }
}

function onWheel(event: WheelEvent) {
  if (phase.value !== 'ready') {
    return
  }
  // deltaMode：0 像素、1 行、2 页；统一折算成像素后按指数缩放，手感更平滑
  const delta =
    event.deltaMode === 1
      ? event.deltaY * 16
      : event.deltaMode === 2
        ? event.deltaY * 400
        : event.deltaY
  zoomAt(zoom.value * Math.exp(-delta * 0.0015), event.clientX, event.clientY)
}

function onDoubleClick(event: MouseEvent) {
  if (phase.value !== 'ready') {
    return
  }
  if (zoom.value > MIN_ZOOM) {
    zoom.value = MIN_ZOOM
    offset.value = { x: 0, y: 0 }
    return
  }
  zoomAt(DOUBLE_CLICK_ZOOM, event.clientX, event.clientY)
}

function onKeydown(event: KeyboardEvent) {
  if (!open.value || event.ctrlKey || event.metaKey || event.altKey) {
    return
  }
  const target = event.target as HTMLElement | null
  if (
    target &&
    (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
  ) {
    return
  }
  switch (event.key) {
    case 'Escape':
      event.preventDefault()
      open.value = false
      break
    case 'ArrowLeft':
      event.preventDefault()
      step(-1)
      break
    case 'ArrowRight':
      event.preventDefault()
      step(1)
      break
    case 'Home':
      event.preventDefault()
      stepTo(0)
      break
    case 'End':
      event.preventDefault()
      stepTo(props.files.length - 1)
      break
    case '+':
    case '=':
      event.preventDefault()
      zoomIn()
      break
    case '-':
    case '_':
      event.preventDefault()
      zoomOut()
      break
    case '0':
      event.preventDefault()
      resetView()
      break
    case 'r':
      rotate(90)
      break
    case 'R':
      rotate(-90)
      break
    case 'f':
    case 'F':
      event.preventDefault()
      void toggleFullscreen()
      break
    default:
      break
  }
}

async function toggleFullscreen() {
  const root = rootRef.value
  if (!root) {
    return
  }
  try {
    if (document.fullscreenElement) {
      await document.exitFullscreen()
    } else {
      await root.requestFullscreen()
    }
  } catch {
    // 浏览器不支持或被拒绝时忽略
  }
}

function onFullscreenChange() {
  isFullscreen.value = document.fullscreenElement === rootRef.value
}

function exitFullscreen() {
  isFullscreen.value = false
  if (document.fullscreenElement && document.fullscreenElement === rootRef.value) {
    void document.exitFullscreen().catch(() => {})
  }
}

/* ---------- 手势：拖动平移、双指捏合缩放、触摸滑动切换、点击空白关闭 ---------- */

interface Point {
  x: number
  y: number
}

const pointers = new Map<number, Point>()
let panStart: { x: number; y: number; offsetX: number; offsetY: number } | null = null
let pinchStart: {
  zoom: number
  dist: number
  midX: number
  midY: number
  offsetX: number
  offsetY: number
} | null = null
let tapStart: { x: number; y: number; time: number; pointerType: string } | null = null
let dragMoved = false

/** 放大后才允许拖动平移（适应窗口时图片完整可见，无需平移） */
const canPan = computed(() => zoom.value > MIN_ZOOM)

function onPointerDown(event: PointerEvent) {
  const el = stageRef.value
  // 仅响应从舞台本身按下的指针，避免影响左右切换按钮等子元素的点击
  if (!el || event.target !== el) {
    return
  }
  if (event.pointerType === 'mouse' && event.button !== 0) {
    return
  }
  pointers.set(event.pointerId, { x: event.clientX, y: event.clientY })
  try {
    el.setPointerCapture(event.pointerId)
  } catch {
    // 某些环境不支持指针捕获，忽略即可
  }

  if (pointers.size === 1) {
    dragMoved = false
    tapStart = { x: event.clientX, y: event.clientY, time: Date.now(), pointerType: event.pointerType }
    if (canPan.value) {
      panStart = {
        x: event.clientX,
        y: event.clientY,
        offsetX: offset.value.x,
        offsetY: offset.value.y,
      }
      dragging.value = true
    }
    return
  }

  if (pointers.size === 2) {
    panStart = null
    dragging.value = false
    tapStart = null
    const [a, b] = [...pointers.values()]
    if (a && b) {
      pinchStart = {
        zoom: zoom.value,
        dist: Math.hypot(a.x - b.x, a.y - b.y) || 1,
        midX: (a.x + b.x) / 2,
        midY: (a.y + b.y) / 2,
        offsetX: offset.value.x,
        offsetY: offset.value.y,
      }
      dragMoved = true
    }
  }
}

function onPointerMove(event: PointerEvent) {
  if (!pointers.has(event.pointerId)) {
    return
  }
  pointers.set(event.pointerId, { x: event.clientX, y: event.clientY })

  if (pointers.size >= 2 && pinchStart) {
    const [a, b] = [...pointers.values()]
    if (!a || !b) {
      return
    }
    dragMoved = true
    const dist = Math.hypot(a.x - b.x, a.y - b.y) || 1
    const midX = (a.x + b.x) / 2
    const midY = (a.y + b.y) / 2
    // 两指中点移动 → 平移
    offset.value = clampOffset(
      pinchStart.offsetX + (midX - pinchStart.midX),
      pinchStart.offsetY + (midY - pinchStart.midY)
    )
    // 两指间距变化 → 以中点为锚点缩放
    zoomAt(pinchStart.zoom * (dist / pinchStart.dist), midX, midY)
    return
  }

  if (panStart) {
    const dx = event.clientX - panStart.x
    const dy = event.clientY - panStart.y
    if (Math.abs(dx) > DRAG_THRESHOLD || Math.abs(dy) > DRAG_THRESHOLD) {
      dragMoved = true
    }
    offset.value = clampOffset(panStart.offsetX + dx, panStart.offsetY + dy)
    return
  }

  if (tapStart && event.pointerType === 'touch') {
    const dx = event.clientX - tapStart.x
    const dy = event.clientY - tapStart.y
    if (Math.abs(dx) > DRAG_THRESHOLD || Math.abs(dy) > DRAG_THRESHOLD) {
      dragMoved = true
    }
  }
}

function onPointerUp(event: PointerEvent) {
  const el = stageRef.value
  if (el?.hasPointerCapture(event.pointerId)) {
    el.releasePointerCapture(event.pointerId)
  }
  pointers.delete(event.pointerId)

  if (pointers.size > 0) {
    // 双指抬起一根：把剩下的一根作为新的拖动起点
    panStart = null
    pinchStart = null
    tapStart = null
    dragging.value = false
    if (pointers.size === 1 && canPan.value) {
      const remaining = [...pointers.values()][0]
      if (remaining) {
        panStart = {
          x: remaining.x,
          y: remaining.y,
          offsetX: offset.value.x,
          offsetY: offset.value.y,
        }
        dragging.value = true
      }
    }
    return
  }

  const start = tapStart
  tapStart = null
  panStart = null
  pinchStart = null
  dragging.value = false
  if (!start) {
    return
  }

  const dx = event.clientX - start.x
  const dy = event.clientY - start.y
  const elapsed = Date.now() - start.time

  // 未放大时，触摸横向滑动切换上一张 / 下一张
  if (start.pointerType === 'touch' && !canPan.value && dragMoved) {
    if (Math.abs(dx) > SWIPE_THRESHOLD && Math.abs(dx) > Math.abs(dy) * 1.4 && elapsed < 800) {
      step(dx < 0 ? 1 : -1)
    }
    return
  }

  // 轻点空白处关闭（点在图片上不关闭）
  if (
    !dragMoved &&
    Math.abs(dx) < 6 &&
    Math.abs(dy) < 6 &&
    elapsed < 500 &&
    !isInsideImage(event.clientX, event.clientY)
  ) {
    open.value = false
  }
}

/** 判断屏幕坐标是否落在当前图片上 */
function isInsideImage(clientX: number, clientY: number) {
  const el = stageRef.value
  if (!el || phase.value !== 'ready') {
    return false
  }
  const rect = el.getBoundingClientRect()
  const centerX = rect.left + rect.width / 2 + offset.value.x
  const centerY = rect.top + rect.height / 2 + offset.value.y
  const { w, h } = displaySize.value
  return Math.abs(clientX - centerX) <= w / 2 + 2 && Math.abs(clientY - centerY) <= h / 2 + 2
}

function resetGestures() {
  pointers.clear()
  panStart = null
  pinchStart = null
  tapStart = null
  dragging.value = false
}

/** 切换图片或重新打开时重置所有状态 */
function resetImageState() {
  resetGestures()
  resetView()
  natural.value = { w: 0, h: 0 }
  attempt.value = 0
}

/* ---------- 舞台尺寸监听、滚动锁定与生命周期 ---------- */

let stageObserver: ResizeObserver | null = null
let previousOverflow = ''

function syncStageSize() {
  const el = stageRef.value
  if (!el) {
    return
  }
  const rect = el.getBoundingClientRect()
  stage.value = { w: rect.width, h: rect.height }
  offset.value = clampOffset(offset.value.x, offset.value.y)
}

function observeStage() {
  const el = stageRef.value
  if (!el) {
    return
  }
  stageObserver?.disconnect()
  stageObserver = new ResizeObserver(() => syncStageSize())
  stageObserver.observe(el)
  syncStageSize()
}

function disconnectStage() {
  stageObserver?.disconnect()
  stageObserver = null
}

/** 打开查看器期间锁定页面滚动 */
function lockBodyScroll(lock: boolean) {
  if (typeof document === 'undefined') {
    return
  }
  if (lock) {
    previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
  } else {
    document.body.style.overflow = previousOverflow
  }
}

function attach() {
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('fullscreenchange', onFullscreenChange)
  lockBodyScroll(true)
}

function detach() {
  window.removeEventListener('keydown', onKeydown)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  lockBodyScroll(false)
  exitFullscreen()
  disconnectStage()
  resetGestures()
}

watch(
  open,
  async (visible) => {
    if (!visible) {
      detach()
      return
    }
    const list = props.files
    const preferred =
      props.startId && list.some((file) => file.id === props.startId)
        ? props.startId
        : (list[0]?.id ?? null)
    if (currentId.value !== preferred) {
      // 由 currentId 监听完成状态重置与相邻图片预加载
      currentId.value = preferred
    } else {
      resetImageState()
      phase.value = preferred ? 'loading' : 'error'
      preloadNeighbors()
    }
    attach()
    await nextTick()
    observeStage()
  },
  { immediate: true }
)

watch(currentId, (id) => {
  resetImageState()
  phase.value = id ? 'loading' : 'error'
  preloadNeighbors()
})

onBeforeUnmount(() => {
  detach()
})
</script>
