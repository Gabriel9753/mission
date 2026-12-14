<script setup lang="ts">
import CreatedStamp from '../../../shared/ui/CreatedStamp.vue'

defineProps<{ created: string; updated?: string }>()
</script>

<template>
  <span class="idea-stamps">
    <CreatedStamp :value="created" />
    <CreatedStamp v-if="updated" :value="updated" label="Aktualisiert am " class="idea-updated-stamp" />
  </span>
</template>
