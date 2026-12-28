<template>
  <BaseModal v-model="open" title="重命名" :subtitle="file?.name" size="sm" :close-on-backdrop="!loading">
    <form id="rename-form" class="flex flex-col gap-3" @submit.prevent="onSubmit">
      <div class="flex flex-col gap-1.5">
        <label class="field-label" for="rename-input">新名称</label>
        <input
          id="rename-input"
          ref="inputRef"
          v-model.trim="name"
          class="input"
          type="text"
          placeholder="请输入新的名称"
          maxlength="255"
          :disabled="loading"
          autocomplete="off"
        />
      </div>
      <p v-if="hint" class="text-[11px] text-[var(--danger)]">{{ hint }}</p>
    </form>

    <template #footer>
      <button type="button" class="btn-secondary" :disabled="loading" @click="open = false">
        取消
      </button>
      <button type="submit" form="rename-form" class="btn-primary" :disabled="loading || !name">
        <LoaderCircle v-if="loading" :size="13" class="animate-spin" />
        <span>保存</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { LoaderCircle } from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { renameFile } from '@/api/file'
import type { FileItem } from '@/types'
import { errorMessage, toast } from '@/utils/toast'

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  file: FileItem | null
}>()

const emit = defineEmits<{
  (e: 'renamed', payload: { id: string; name: string }): void
}>()

const name = ref('')
const hint = ref('')
const loading = ref(false)
const inputRef = ref<HTMLInputElement | null>(null)

watch(open, async (visible) => {
  if (!visible) {
    return
  }
  name.value = props.file?.name ?? ''
  hint.value = ''
  await nextTick()
  inputRef.value?.focus()
  inputRef.value?.select()
})

function validate(value: string): string {
  if (!value) {
    return '名称不能为空'
  }
  if (value.includes('/') || value.includes('\\')) {
    return '名称不能包含斜杠'
  }
  if (value === '.' || value === '..') {
    return '名称无效'
  }
  return ''
}

async function onSubmit() {
  const file = props.file
  if (!file || loading.value) {
    return
  }
  const value = name.value
  const message = validate(value)
  if (message) {
    hint.value = message
    return
  }
  if (value === file.name) {
    open.value = false
    return
  }

  loading.value = true
  hint.value = ''
  try {
    await renameFile(file.id, value)
    toast.success('重命名成功')
    emit('renamed', { id: file.id, name: value })
    open.value = false
  } catch (error) {
    hint.value = errorMessage(error, '重命名失败')
  } finally {
    loading.value = false
  }
}
</script>
