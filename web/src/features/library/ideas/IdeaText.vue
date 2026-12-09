<script lang="ts">
export type { InlineImage } from './ideaMarkdown'
</script>

<script setup lang="ts">
import { computed } from 'vue'
import { renderIdeaText, type InlineImage, type RenderedIdeaText } from './ideaMarkdown'

const props = defineProps<{ text: string; images?: readonly InlineImage[]; document?: RenderedIdeaText }>()
const rendered = computed(() => props.document ?? renderIdeaText(props.text, props.images))
</script>

<template>
  <div class="note-content idea-document" v-html="rendered.html"></div>
</template>

<style>
.idea-color-rot { color: #ff9aab; }
.idea-color-orange { color: #ffc186; }
.idea-color-gruen { color: #8ed7a7; }
.idea-color-blau { color: #96c9ff; }
.idea-color-violett { color: #cfb3ff; }

:is([data-theme=light], [data-theme=sepia]) .idea-color-rot { color: #a32042; }
:is([data-theme=light], [data-theme=sepia]) .idea-color-orange { color: #8c4b03; }
:is([data-theme=light], [data-theme=sepia]) .idea-color-gruen { color: #1a693b; }
:is([data-theme=light], [data-theme=sepia]) .idea-color-blau { color: #1e5d9f; }
:is([data-theme=light], [data-theme=sepia]) .idea-color-violett { color: #68469b; }
</style>
