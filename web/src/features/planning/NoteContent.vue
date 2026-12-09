<script lang="ts">
import MarkdownIt from 'markdown-it'

const markdown = new MarkdownIt({ html: false, linkify: false, breaks: true }).disable('image')
</script>

<script setup lang="ts">
defineProps<{ text: string }>()
</script>

<template>
  <div class="note-content" v-html="markdown.render(text)"></div>
</template>
