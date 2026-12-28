<template>
  <BaseModal v-model="open" title="新建文件夹" size="sm" :close-on-backdrop="!loading">
    <form id="new-folder-form" class="flex flex-col gap-3" @submit.prevent="onSubmit">
      <div class="flex flex-col gap-1.5">
        <label class="field-label" for="folder-input">文件夹名称</label>
        <input
          id="folder-input"
          ref="inputRef"
          v-model.trim="name"
          class="input"
          type="text"
          placeholder="例如：照片、文档"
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
      <button type="submit" form="new-folder-form" class="btn-primary" :disabled="loading || !name">
        <LoaderCircle v-if="loading" :size="13" class="animate-spin" />
        <span>创建</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { LoaderCircle } from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { createFolder } from '@/api/file'
import type { FileItem } from '@/types'
import { errorMessage, toast } from '@/utils/toast'

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  parentId: string | null
  channelId: number
}>()

const emit = defineEmits<{
  (e: 'created', file: FileItem): void
}>()

const name = ref('')
const hint = ref('')
const loading = ref(false)
const inputRef = ref<HTMLInputElement | null>(null)

watch(open, async (visible) => {
  if (!visible) {
    return
  }
  name.value = ''
  hint.value = ''
  await nextTick()
  inputRef.value?.focus()
})

async function onSubmit() {
  if (loading.value) {
    return
  }
  const value = name.value
  if (!value) {
    hint.value = '请输入文件夹名称'
    return
  }
  if (value.includes('/') || value.includes('\\') || value === '.' || value === '..') {
    hint.value = '名称不能包含斜杠或为 . / ..'
    return
  }
  if (!props.channelId) {
    hint.value = '请先选择频道后再创建文件夹'
    return
  }

  loading.value = true
  hint.value = ''
  try {
    const folder = await createFolder(value, props.parentId ?? null, props.channelId)
    toast.success('文件夹已创建')
    emit('created', folder)
    open.value = false
  } catch (error) {
    hint.value = errorMessage(error, '创建失败')
  } finally {
    loading.value = false
  }
}
</script>
