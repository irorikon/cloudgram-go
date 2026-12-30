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
        <span class="hidden sm:inline">{{ summaryText }}</span>
        <!-- 回收站属于低频功能，放在页脚入口，避免占用页头空间；访客只读模式不显示 -->
        <RouterLink
          v-if="!isGuest"
          class="inline-flex items-center gap-1 transition-colors hover:text-[var(--primary)]"
          :class="route.name === 'trash' ? 'text-[var(--primary)]' : ''"
          to="/trash"
          title="回收站"
        >
          <Trash2 :size="12" />
          <span class="hidden sm:inline">回收站</span>
        </RouterLink>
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
import { RouterLink, useRoute } from 'vue-router'
import { Info, Trash2 } from 'lucide-vue-next'
import { version } from '../../package.json'
import AppLogo from '@/components/AppLogo.vue'
import GithubIcon from '@/components/GithubIcon.vue'
import { useUserStore } from '@/store/user'

const props = withDefaults(
  defineProps<{
    fileCount?: number
    folderCount?: number
    /** 自定义页脚摘要（如回收站页显示条目统计），留空时按文件夹 / 文件数量展示 */
    summary?: string
  }>(),
  {
    fileCount: 0,
    folderCount: 0,
    summary: '',
  }
)

const route = useRoute()
const userStore = useUserStore()
const isGuest = computed(() => !userStore.isLoggedIn)

const summaryText = computed(
  () => props.summary || `${props.folderCount} 个文件夹 · ${props.fileCount} 个文件`
)
</script>
