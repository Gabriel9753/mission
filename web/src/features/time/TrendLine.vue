<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'

const props = defineProps<{ values: number[]; maximum: number }>()
const canvas = ref<HTMLCanvasElement>()
let resize: ResizeObserver | undefined
let theme: MutationObserver | undefined

function draw() {
  const element = canvas.value
  const context = element?.getContext('2d')
  if (!element || !context) return
  const { width, height, left } = element.getBoundingClientRect()
  if (!width || !height) return
  const scale = window.devicePixelRatio || 1
  element.width = Math.round(width * scale)
  element.height = Math.round(height * scale)
  if (!props.values.some(value => value > 0)) return
  const bars = Array.from(element.parentElement?.querySelectorAll('.bar-track') ?? [])
  if (bars.length !== props.values.length) return
  context.scale(scale, scale)
  context.strokeStyle = getComputedStyle(element).color
  context.lineWidth = 1.25
  context.beginPath()
  bars.forEach((bar, index) => {
    const rect = bar.getBoundingClientRect()
    const x = rect.left - left + rect.width / 2
    const y = 2 + (1 - props.values[index] / props.maximum) * (height - 4)
    if (index === 0) context.moveTo(x, y)
    else context.lineTo(x, y)
  })
  context.stroke()
}

watch(() => [props.values, props.maximum], draw, { flush: 'post' })
onMounted(() => {
  if (!canvas.value) return
  resize = new ResizeObserver(draw)
  resize.observe(canvas.value)
  theme = new MutationObserver(draw)
  theme.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-palette', 'data-font'] })
  draw()
})
onUnmounted(() => { resize?.disconnect(); theme?.disconnect() })
</script>

<template>
  <canvas ref="canvas" class="trend-line" aria-hidden="true"></canvas>
</template>
