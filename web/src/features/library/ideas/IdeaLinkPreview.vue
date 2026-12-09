<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowUpRight, Link2, Video } from '@lucide/vue'
import { webLink } from '../../capture/captureText'
import { t } from '../../../shared/i18n/language'
import type { IdeaLink } from '../ideaLibrary'

const props = defineProps<{ url: string; link?: IdeaLink; ideaId: number; detail?: boolean }>()
const address = computed(() => webLink(props.url))
const thumbnail = computed(() => {
  if (!props.link?.thumbnail) return ''
  return props.link.id ? '/api/v1/ideas/link-thumbnails/' + props.link.id : '/api/v1/ideas/thumbnail/' + props.ideaId
})
const thumbnailFailed = ref(false)
watch([thumbnail, () => props.link?.processed, () => props.url], () => { thumbnailFailed.value = false })
</script>

<template>
  <section v-if="address" class="idea-preview">
    <a class="idea-preview-link" :href="address.href" target="_blank" rel="noopener noreferrer">
      <img v-if="thumbnail && !thumbnailFailed" class="idea-link-thumbnail" :src="thumbnail" alt="" loading="lazy"
           decoding="async" @error="thumbnailFailed = true">
      <span v-else class="idea-media-icon"><Video v-if="link?.video" :size="17" aria-hidden="true" /><Link2 v-else :size="17" aria-hidden="true" /></span>
      <span><small>{{ address.hostname }}</small><strong>{{ link?.title || address.pathname.replace(/^\/$/, '') || address.hostname }}</strong></span>
      <ArrowUpRight :size="17" aria-hidden="true" />
    </a>
    <p v-if="link?.description && (detail || link.video)" class="idea-description">{{ link.description }}</p>
    <p v-if="link && !link.processed" class="idea-process">{{ t('Vorschau wird geladen …') }}</p>
    <p v-else-if="link?.processingError" class="idea-process">{{ t(link.processingError) }}</p>
  </section>
</template>

<style scoped>
.idea-link-thumbnail {
  display: block;
  width: clamp(3.55rem, 9.5vw, 6.25rem);
  aspect-ratio: 16 / 10;
  border-radius: .42rem;
  background: var(--surface-raised);
  object-fit: cover;
}
</style>
