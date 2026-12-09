<script setup lang="ts">
import type { Component } from 'vue'
defineProps<{ icon: Component; title: string; detail?: string }>()
</script>

<template>
  <div class="empty-state">
    <component :is="icon" class="empty-icon" :size="21" aria-hidden="true" />
    <div><strong>{{ title }}</strong><p v-if="detail">{{ detail }}</p></div>
    <slot />
  </div>
</template>
