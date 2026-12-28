<template>
  <nav class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto text-xs whitespace-nowrap">
    <template v-for="(crumb, index) in crumbs" :key="crumb.id">
      <ChevronRight
        v-if="index > 0"
        :size="13"
        class="shrink-0 text-[var(--text-muted)]"
        aria-hidden="true"
      />
      <button
        type="button"
        class="flex max-w-[200px] shrink-0 cursor-pointer items-center gap-1.5 rounded-md px-2 py-1 transition-colors"
        :class="
          index === crumbs.length - 1
            ? 'bg-[var(--surface-high)] font-medium text-[var(--text-primary)]'
            : 'text-[var(--text-secondary)] hover:bg-[var(--surface-high)] hover:text-[var(--text-primary)]'
        "
        :title="crumb.name"
        @click="emit('navigate', index)"
      >
        <House v-if="crumb.root" :size="13" class="shrink-0 text-[var(--primary)]" />
        <Folder v-else :size="13" class="shrink-0 text-[var(--warning)]" />
        <span class="truncate">{{ crumb.name }}</span>
      </button>
    </template>
  </nav>
</template>

<script setup lang="ts">
import { ChevronRight, Folder, House } from 'lucide-vue-next'
import type { BreadcrumbItem } from '@/types/breadcrumb'

defineProps<{
  crumbs: BreadcrumbItem[]
}>()

const emit = defineEmits<{
  (e: 'navigate', index: number): void
}>()
</script>
