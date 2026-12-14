<script setup lang="ts">
import { computed } from 'vue'
import { ExternalLink, FileText } from '@lucide/vue'
import { splitSource } from '../../capture/captureText'
import { fileSize, fileURL, ideaLinks, type Idea, type IdeaFile } from '../ideaLibrary'
import { renderIdeaText } from './ideaMarkdown'
import { t } from '../../../shared/i18n/language'
import IdeaText from './IdeaText.vue'
import IdeaLinkPreview from './IdeaLinkPreview.vue'

const props = defineProps<{ idea: Idea; detail?: boolean }>()
const links = computed(() => ideaLinks(props.idea))
const source = computed(() => links.value.length > 1 ? { text: props.idea.body, link: null } : splitSource(props.idea.body))
const excerpted = computed(() => !props.detail && (source.value.text.length > 340 || source.value.text.split('\n').length > 6))
const displayedText = computed(() => {
  const { text } = source.value
  if (!excerpted.value) return text
  return text.slice(0, 340).split('\n').slice(0, 6).join('\n').trimEnd() + ' …'
})
const images = computed(() => props.idea.files?.filter(file => file.mime.startsWith('image/')) ?? [])
const imageKey = (file: IdeaFile) => file.inlineKey || 'attachment-' + file.id
const document = computed(() => renderIdeaText(displayedText.value,
  images.value.map(file => ({ key: imageKey(file), name: file.name, url: fileURL(file.id) }))))
const gallery = computed(() => excerpted.value ? [] : images.value.filter(file => !document.value.references.has(imageKey(file))))
const pdfs = computed(() => props.idea.files?.filter(file => file.mime === 'application/pdf') ?? [])
</script>

<template>
  <div class="idea-content">
    <h3 v-if="idea.title">{{ idea.title }}</h3>
    <IdeaText v-if="displayedText"  :text="displayedText" :document="document" />
    <p v-if="excerpted" class="idea-excerpt-note">{{ t('Ganze Idee öffnen') }}</p>
    <IdeaLinkPreview v-for="link in links" :key="link.id ?? link.url" :idea-id="idea.id" :url="link.url" :link="link" :detail="detail" />
    <IdeaLinkPreview v-if="!links.length && source.link" :idea-id="idea.id" :url="source.link.href" :detail="detail" />
    <ul v-if="gallery.length" class="idea-image-grid">
      <li v-for="image in gallery" :key="image.id">
        <a :href="fileURL(image.id)" target="_blank" rel="noopener" :title="image.name">
          <img :src="fileURL(image.id)" :alt="image.name" loading="lazy" decoding="async">
          <span v-if="image.mime === 'image/gif'" class="idea-image-format">GIF</span>
        </a>
      </li>
    </ul>
    <div v-for="file in pdfs" :key="file.id" class="idea-preview idea-pdf">
      <a class="idea-preview-link" :href="fileURL(file.id)" target="_blank" rel="noopener">
        <span class="idea-media-icon"><FileText :size="17" aria-hidden="true" /></span>
        <span><small>PDF · {{ fileSize(file.size) }}</small><strong>{{ file.name }}</strong></span>
        <ExternalLink :size="15" aria-hidden="true" />
      </a>
      <p v-if="!file.processed" class="idea-process">{{ t('PDF-Text wird gelesen …') }}</p>
      <p v-else-if="file.processingError && !file.summary && !file.summaryPending" class="idea-process">{{ t(file.processingError) }}</p>
    </div>
  </div>
</template>

