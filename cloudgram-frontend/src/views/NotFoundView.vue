<template>
  <div class="flex h-full flex-col items-center justify-center gap-4 px-4 text-center">
    <div class="font-mono text-6xl font-semibold text-[var(--surface-highest)]">404</div>
    <div>
      <h1 class="text-sm font-semibold">页面不存在</h1>
      <p class="mt-1 text-xs text-[var(--text-muted)]">你访问的路径可能已被移除或输入有误</p>
    </div>
    <RouterLink to="/" class="btn-primary">
      <House :size="14" />
      返回首页
    </RouterLink>
  </div>
</template>

<script setup lang="ts">
import { House } from 'lucide-vue-next'
</script>
