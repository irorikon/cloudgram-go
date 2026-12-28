<template>
  <footer class="shrink-0 border-t border-[var(--border)] bg-[var(--surface)]">
    <div
      class="app-container flex h-9 items-center justify-between gap-3 px-4 text-[11px] text-[var(--text-muted)]"
    >
      <div class="flex min-w-0 items-center gap-2">
        <AppLogo class="h-3.5 w-3.5 shrink-0" />
        <span class="truncate">CloudGram · 基于 Telegram 的无限云盘</span>
      </div>

      <div class="flex shrink-0 items-center gap-3">
        <span class="hidden sm:inline">{{ summary }}</span>
        <RouterLink
          class="inline-flex items-center gap-1 transition-colors hover:text-[var(--primary)]"
          to="/about"
          title="关于 CloudGram"
        >
          <Info :size="12" />
          <span class="hidden sm:inline">关于</span>
        </RouterLink>
        <a
          class="inline-flex items-center gap-1 transition-colors hover:text-[var(--primary)]"
          href="https://github.com/irorikon/cloudgram-go"
          target="_blank"
          rel="noopener noreferrer"
        >
          <GithubIcon :size="12" />
          <span class="hidden sm:inline">GitHub</span>
        </a>
        <span class="font-mono">v{{ version }}</span>
      </div>
    </div>
  </footer>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { Info } from 'lucide-vue-next'
import { version } from '../../package.json'
import AppLogo from '@/components/AppLogo.vue'
import GithubIcon from '@/components/GithubIcon.vue'

const props = withDefaults(
  defineProps<{
    fileCount?: number
    folderCount?: number
  }>(),
  {
    fileCount: 0,
    folderCount: 0,
  }
)

const summary = computed(() => `${props.folderCount} 个文件夹 · ${props.fileCount} 个文件`)
</script>
