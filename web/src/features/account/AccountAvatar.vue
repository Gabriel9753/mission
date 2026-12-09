<script setup lang="ts">
import { computed, ref, watch } from 'vue'
const props = defineProps<{ username: string; name?: string; version?: number }>()
const failed = ref(false)
const initials = computed(() => (props.name?.trim() || props.username).split(/\s+/).slice(0, 2)
  .map((word, index, words) => word.slice(0, words.length > 1 ? 1 : 2)).join('').toUpperCase())
watch(() => props.version, () => { failed.value = false })
</script>

<template>
  <span class="avatar" aria-hidden="true">
    <img v-if="version && !failed" :src="'/api/v1/account/avatar?v=' + version" alt="" @error="failed = true">
    <template v-else>{{ initials }}</template>
  </span>
</template>
