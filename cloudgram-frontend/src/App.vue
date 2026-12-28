<template>
  <div class="h-full overflow-hidden bg-[var(--canvas)] font-sans text-[var(--text-primary)]">
    <RouterView />
    <ToastHost />
  </div>
</template>

<script setup lang="ts">
import { RouterView } from 'vue-router'
import ToastHost from '@/components/ToastHost.vue'
</script>
