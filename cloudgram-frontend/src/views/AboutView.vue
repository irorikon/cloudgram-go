<template>
  <div class="h-full overflow-y-auto px-4 py-10">
    <div class="mx-auto max-w-2xl">
      <RouterLink
        to="/"
        class="mb-6 inline-flex items-center gap-1.5 text-xs text-[var(--text-secondary)] transition-colors hover:text-[var(--primary)]"
      >
        <ArrowLeft :size="14" />
        返回首页
      </RouterLink>

      <section
        class="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-xl shadow-black/30"
      >
        <div class="flex items-center gap-3">
          <AppLogo class="h-12 w-12 shrink-0" />
          <div>
            <h1 class="text-lg font-semibold tracking-tight">CloudGram</h1>
            <p class="text-xs text-[var(--text-muted)]">把 Telegram 变成你的私人无限云盘</p>
          </div>
        </div>

        <p class="mt-5 text-xs leading-relaxed text-[var(--text-secondary)]">
          CloudGram 将文件切分为多个分片，加密传输到你的 Telegram 私有频道中保存。<br />
          前端基于 Vue 3 + Vite + Tailwind CSS 构建，支持在线预览图片、视频、音频、PDF、Markdown、代码高亮、JSON、CSV/TSV、字幕时间轴、Word / Excel / PPTX、EPUB 电子书与字体文件；压缩包不提供在线预览，可直接下载。
        </p>

        <div class="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div
            v-for="feature in features"
            :key="feature.title"
            class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] p-3"
          >
            <div class="flex items-center gap-2">
              <component :is="feature.icon" :size="14" class="text-[var(--primary)]" />
              <span class="text-xs font-medium">{{ feature.title }}</span>
            </div>
            <p class="mt-1.5 text-[11px] leading-relaxed text-[var(--text-muted)]">
              {{ feature.desc }}
            </p>
          </div>
        </div>

        <div class="mt-6 flex flex-wrap items-center gap-3 border-t border-[var(--border)] pt-5">
          <a
            class="btn-secondary"
            href="https://github.com/irorikon/cloudgram-go"
            target="_blank"
            rel="noopener noreferrer"
          >
            <GithubIcon :size="13" />
            源码仓库
          </a>
          <span class="text-[11px] text-[var(--text-muted)]">
            v{{ version }} · {{ year }} © CloudGram
          </span>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ArrowLeft, BookOpen, FolderTree, HardDrive, Shield, Zap } from 'lucide-vue-next'
import { version } from '../../package.json'
import AppLogo from '@/components/AppLogo.vue'
import GithubIcon from '@/components/GithubIcon.vue'

const year = new Date().getFullYear()

const features = [
  { icon: HardDrive, title: '无限容量', desc: '文件分片存储于 Telegram 频道，容量只取决于 Telegram 的限制。' },
  { icon: Zap, title: '断点续传', desc: '大文件按分片上传，失败自动重试，支持 Range 的流式下载与在线播放。' },
  { icon: FolderTree, title: '目录管理', desc: '支持文件夹创建、重命名、移动、批量删除与打包下载。' },
  { icon: BookOpen, title: '在线预览', desc: '图片、音视频、PDF、Markdown、代码高亮、JSON/CSV、字幕、Office 文档、EPUB 与字体可直接在浏览器中查看；压缩包请直接下载。' },
]
</script>
