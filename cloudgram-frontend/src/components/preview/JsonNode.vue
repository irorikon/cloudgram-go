<template>
  <div class="json-node font-mono text-[11px] leading-6">
    <template v-if="isContainer">
      <div class="flex items-start gap-0.5">
        <button
          type="button"
          class="mt-[3px] flex h-[15px] w-[15px] shrink-0 cursor-pointer items-center justify-center rounded text-[var(--text-muted)] transition-colors hover:bg-[var(--surface-high)] hover:text-[var(--text-primary)]"
          :aria-label="expanded ? '收起节点' : '展开节点'"
          @click="toggle"
        >
          <ChevronDown v-if="expanded" :size="12" />
          <ChevronRight v-else :size="12" />
        </button>
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-baseline gap-x-1">
            <span v-if="!headerless && nodeKey" class="json-key">{{ keyText }}</span>
            <span class="text-[var(--text-muted)]">{{ openBracket }}</span>
            <button
              v-if="!expanded"
              type="button"
              class="cursor-pointer text-[var(--text-muted)] hover:text-[var(--text-primary)]"
              @click="toggle"
            >
              <span v-if="entries.length > 0" class="px-1 text-[var(--text-muted)]">…</span>
              <span v-if="entries.length > 0" class="text-[10px] text-[var(--text-muted)]">{{ summaryText }}</span>
              <span class="text-[var(--text-muted)]">{{ closeBracket }}{{ last ? ',' : '' }}</span>
            </button>
            <span v-else-if="entries.length === 0" class="text-[var(--text-muted)]">
              {{ closeBracket }}{{ last ? ',' : '' }}
            </span>
          </div>

          <template v-if="expanded && entries.length > 0">
            <div class="ml-1 border-l border-[var(--border)] pl-3">
              <JsonNode
                v-for="(entry, index) in entries"
                :key="`${entry.key}:${index}`"
                :node-key="entry.key"
                :value="entry.value"
                :depth="depth + 1"
                :last="index === entries.length - 1"
                :key-is-index="entry.isIndex"
                :expand-mode="expandMode"
              />
            </div>
            <div class="ml-1 pl-3">
              <span class="text-[var(--text-muted)]">{{ closeBracket }}{{ last ? ',' : '' }}</span>
            </div>
          </template>
        </div>
      </div>
    </template>

    <div v-else class="flex items-start gap-0.5">
      <span class="h-[15px] w-[15px] shrink-0" />
      <div class="min-w-0 flex-1 break-words whitespace-pre-wrap">
        <span v-if="!headerless && nodeKey" class="json-key">{{ keyText }}</span>
        <span :class="valueClass">{{ displayValue }}</span><span v-if="!last" class="text-[var(--text-muted)]">,</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronDown, ChevronRight } from 'lucide-vue-next'
import type { JsonExpandMode } from '@/types/preview'

const props = withDefaults(
  defineProps<{
    value: unknown
    nodeKey?: string
    depth?: number
    last?: boolean
    headerless?: boolean
    keyIsIndex?: boolean
    expandMode?: JsonExpandMode
  }>(),
  {
    nodeKey: '',
    depth: 0,
    last: false,
    headerless: false,
    keyIsIndex: false,
    expandMode: 'default',
  }
)

interface ChildEntry {
  key: string
  value: unknown
  isIndex: boolean
}

const isArray = computed(() => Array.isArray(props.value))
const isObject = computed(
  () => props.value !== null && typeof props.value === 'object' && !isArray.value
)
const isContainer = computed(() => isArray.value || isObject.value)

const entries = computed<ChildEntry[]>(() => {
  if (isArray.value) {
    return (props.value as unknown[]).map((item, index) => ({
      key: String(index),
      value: item,
      isIndex: true,
    }))
  }
  if (isObject.value) {
    return Object.entries(props.value as Record<string, unknown>).map(([key, item]) => ({
      key,
      value: item,
      isIndex: false,
    }))
  }
  return []
})

const openBracket = computed(() => (isArray.value ? '[' : '{'))
const closeBracket = computed(() => (isArray.value ? ']' : '}'))

const summaryText = computed(() => {
  if (isArray.value) {
    return `${entries.value.length} 项`
  }
  return `${entries.value.length} 个字段`
})

const expanded = ref(false)

function applyExpandMode(mode: JsonExpandMode) {
  if (mode === 'all') {
    expanded.value = true
  } else if (mode === 'none') {
    expanded.value = false
  } else {
    expanded.value = props.depth < 1
  }
}

watch([() => props.expandMode, () => props.depth], ([mode]) => {
  applyExpandMode(mode)
}, { immediate: true })

function toggle() {
  expanded.value = !expanded.value
}

const keyText = computed(() => {
  if (props.keyIsIndex) {
    return `${props.nodeKey}: `
  }
  return `${JSON.stringify(props.nodeKey)}: `
})

const primitiveType = computed<'string' | 'number' | 'boolean' | 'null' | 'other'>(() => {
  const value = props.value
  if (value === null) {
    return 'null'
  }
  if (typeof value === 'string') {
    return 'string'
  }
  if (typeof value === 'number') {
    return 'number'
  }
  if (typeof value === 'boolean') {
    return 'boolean'
  }
  return 'other'
})

const displayValue = computed(() => {
  const value = props.value
  if (value === null) {
    return 'null'
  }
  if (typeof value === 'string') {
    return JSON.stringify(value)
  }
  return String(value)
})

const valueClass = computed(() => {
  switch (primitiveType.value) {
    case 'string':
      return 'text-[var(--success)]'
    case 'number':
      return 'text-[var(--secondary)]'
    case 'boolean':
      return 'text-[var(--warning)]'
    case 'null':
      return 'text-[var(--text-muted)] italic'
    default:
      return 'text-[var(--text-primary)]'
  }
})
</script>

<style scoped>
.json-key {
  color: var(--secondary);
}
</style>
