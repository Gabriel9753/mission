<script setup lang="ts">
import { computed } from 'vue'
import CreatedStamp from '../../../shared/ui/CreatedStamp.vue'
import { account } from '../../../app/session'
import { wallTime } from '../../../shared/planner'

const props = defineProps<{ created: string; updated?: string }>()
const modifiedAt = computed(() => {
  if (!props.updated) return
  const zone = account.value?.timezone ?? 'Europe/Berlin'
  if (wallTime(props.updated, zone).slice(0, 10) !== wallTime(props.created, zone).slice(0, 10)) return props.updated
})
</script>

<template>
  <span class="idea-stamps">
    <CreatedStamp :value="created" />
    <CreatedStamp v-if="modifiedAt" :value="modifiedAt" label="Aktualisiert am " class="idea-updated-stamp" />
  </span>
</template>
