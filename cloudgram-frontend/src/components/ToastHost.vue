<template>
  <div
    class="pointer-events-none fixed top-4 right-4 z-[100] flex w-[320px] max-w-[calc(100vw-2rem)] flex-col gap-2"
  >
    <TransitionGroup name="toast">
      <div
        v-for="item in toasts"
        :key="item.id"
        class="pointer-events-auto flex items-start gap-2 rounded-lg border bg-[var(--surface-container)] px-3 py-2.5 shadow-xl"
        :class="styleFor(item.type)"
      >
        <component
          :is="iconFor(item.type)"
          :size="14"
          class="mt-0.5 shrink-0"
          :class="iconClassFor(item.type)"
        />
        <span class="min-w-0 flex-1 text-xs leading-relaxed break-words text-[var(--text-primary)]">
          {{ item.message }}
        </span>
        <button
          type="button"
          class="shrink-0 cursor-pointer rounded p-0.5 text-[var(--text-muted)] transition-colors hover:text-[var(--text-primary)]"
          aria-label="关闭提示"
          @click="removeToast(item.id)"
        >
          <X :size="12" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<script setup lang="ts">
import { CircleCheck, CircleX, Info, TriangleAlert, X } from 'lucide-vue-next'
import type { Component } from 'vue'
import { removeToast, toasts, type ToastItem } from '@/utils/toast'

type ToastType = ToastItem['type']

const icons: Record<ToastType, Component> = {
  success: CircleCheck,
  error: CircleX,
  warning: TriangleAlert,
  info: Info,
}

const borders: Record<ToastType, string> = {
  success: 'border-[var(--success)]/40',
  error: 'border-[var(--danger)]/40',
  warning: 'border-[var(--warning)]/40',
  info: 'border-[var(--border-subtle)]',
}

const iconClasses: Record<ToastType, string> = {
  success: 'text-[var(--success)]',
  error: 'text-[var(--danger)]',
  warning: 'text-[var(--warning)]',
  info: 'text-[var(--secondary)]',
}

function iconFor(type: ToastType): Component {
  return icons[type]
}

function styleFor(type: ToastType): string {
  return borders[type]
}

function iconClassFor(type: ToastType): string {
  return iconClasses[type]
}
</script>
