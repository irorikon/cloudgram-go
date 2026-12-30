<template>
  <Teleport to="body">
    <Transition name="modal">
      <div
        v-if="modelValue"
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
        @mousedown.self="onBackdrop"
      >
        <div
          class="flex max-h-[90vh] flex-col overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--surface)] shadow-2xl shadow-black/60"
          :class="[size === 'auto' ? 'w-fit' : 'w-full', widthClass]"
        >
          <header class="flex items-start gap-3 border-b border-[var(--border)] px-4 py-3">
            <div class="min-w-0 flex-1">
              <h2 class="truncate text-sm font-semibold text-[var(--text-primary)]">
                {{ title }}
              </h2>
              <p
                v-if="subtitle"
                class="mt-0.5 truncate text-[11px] text-[var(--text-muted)]"
                :title="subtitle"
              >
                {{ subtitle }}
              </p>
            </div>
            <button type="button" class="btn-icon shrink-0" aria-label="关闭" @click="close">
              <X :size="16" />
            </button>
          </header>

          <div class="min-h-0 flex-1 overflow-y-auto px-4 py-4">
            <slot />
          </div>

          <footer
            v-if="$slots.footer"
            class="flex items-center justify-end gap-2 border-t border-[var(--border)] px-4 py-3"
          >
            <slot name="footer" />
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, watch } from 'vue'
import { X } from 'lucide-vue-next'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    title: string
    subtitle?: string
    size?: 'sm' | 'md' | 'lg' | 'xl' | 'full' | 'auto'
    closeOnBackdrop?: boolean
  }>(),
  {
    subtitle: '',
    size: 'md',
    closeOnBackdrop: true,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'close'): void
}>()

const sizeMap: Record<NonNullable<typeof props.size>, string> = {
  sm: 'max-w-sm',
  md: 'max-w-md',
  lg: 'max-w-lg',
  xl: 'max-w-2xl',
  full: 'max-w-[min(1100px,94vw)]',
  auto: 'min-w-[min(100%,18rem)] max-w-[min(1100px,94vw)]',
}

const widthClass = computed(() => sizeMap[props.size ?? 'md'])

function close() {
  emit('update:modelValue', false)
  emit('close')
}

function onBackdrop() {
  if (props.closeOnBackdrop) {
    close()
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && props.modelValue) {
    close()
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      window.addEventListener('keydown', onKeydown)
    } else {
      window.removeEventListener('keydown', onKeydown)
    }
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
})
</script>
