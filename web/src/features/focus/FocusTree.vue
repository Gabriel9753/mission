<script setup lang="ts">
import { t } from '../../shared/i18n/language'
import { computed, onMounted, onUnmounted, ref, useId, watch } from 'vue'

const props = defineProps<{ progress: number; summary: string }>()
const canvas = ref<HTMLCanvasElement>()
const caption = useId()
const progress = computed(() => Math.min(1, Math.max(0, props.progress)))
const percent = computed(() => Math.floor(progress.value * 100))
let observer: ResizeObserver
let themeObserver: MutationObserver

type Point = { x: number; y: number }
type Branch = { from: Point; bend: Point; to: Point; width: number; start: number; end: number }
type Leaf = { point: Point; angle: number; size: number; start: number; tone: number }
const branches: Branch[] = []
const leaves: Leaf[] = []

let seed = 2707
function random() {
  seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0
  return seed / 4294967296
}

const clamp = (value: number) => Math.max(0, Math.min(1, value))
const smooth = (value: number) => value * value * (3 - 2 * value)
const interpolate = (a: Point, b: Point, n: number) => ({ x: a.x + (b.x - a.x) * n, y: a.y + (b.y - a.y) * n })
const point = (x: number, y: number) => ({ x, y })

function branch(from: Point, bend: Point, to: Point, width: number, start: number, end: number) {
  const result = { from, bend, to, width, start, end }
  branches.push(result)
  return result
}

function at(entry: Branch, t: number) {
  return interpolate(interpolate(entry.from, entry.bend, t), interpolate(entry.bend, entry.to, t), t)
}

const trunk = branch(point(120, 192), point(134, 149), point(115, 112), 5.5, 0, .32)
const stem = branch(trunk.to, point(105, 88), point(119, 48), 3.8, .22, .56)
const arms = [
  branch(at(trunk, .57), point(94, 137), point(65, 109), 2.9, .2, .54),
  branch(at(trunk, .9), point(146, 125), point(178, 96), 3, .28, .59),
  branch(at(stem, .29), point(90, 83), point(67, 66), 2.4, .37, .68),
  branch(at(stem, .61), point(138, 73), point(159, 51), 1.85, .43, .73),
  branch(at(stem, .9), point(109, 46), point(101, 32), 1.45, .52, .76),
  branch(stem.to, point(125, 40), point(130, 26), 1.02, .54, .78),
]

for (const arm of arms) {
  for (let i = 0; i < 5; i++) {
    const from = at(arm, .47 + i * .126)
    const angle = (-175 + (i * 49 + random() * 39)) * Math.PI / 180
    const length = 10 + random() * 15
    const end = point(from.x + Math.cos(angle) * length, from.y - 4 - Math.abs(Math.sin(angle)) * length * .76)
    const start = Math.max(arm.end - .09, .46) + i * .016
    const twig = branch(from, point((from.x + end.x) / 2, from.y - 3), end, .8 + random() * .46, start, start + .16)
    for (let n = 0; n < 13; n++) {
      const spread = n / 12
      const mid = at(twig, .53 + random() * .47)
      const dx = (random() - .5) * (12 + 15 * spread)
      const dy = (random() - .61) * (8 + 14 * spread)
      leaves.push({
        point: point(mid.x + dx, mid.y + dy), angle: (random() - .5) * 3.2, size: 1.12 + random() * 2.8,
        start: .55 + random() * .34 + i * .010, tone: Math.floor(random() * 4),
      })
    }
  }
}

function render() {
  const element = canvas.value
  const ctx = element?.getContext('2d')
  if (!element || !ctx) return
  const { width, height } = element.getBoundingClientRect()
  if (width <= 0 || height <= 0) return
  const dpr = Math.min(devicePixelRatio, 2)
  const pixelWidth = Math.round(width * dpr), pixelHeight = Math.round(height * dpr)
  if (element.width !== pixelWidth) element.width = pixelWidth
  if (element.height !== pixelHeight) element.height = pixelHeight
  ctx.setTransform(pixelWidth / 240, 0, 0, pixelHeight / 192, 0, 0)
  ctx.clearRect(0, 0, 240, 192)
  const p = progress.value
  const light = document.documentElement.dataset.theme !== 'dark'
  const bark = light ? '#607d65' : '#829f87'
  const hues = light ? ['#6e8c63', '#4e826b', '#7e9d80', '#527862'] : ['#99bd87', '#7db7a0', '#accda0', '#719586']

  const halo = ctx.createRadialGradient(119, 108, 18, 119, 108, 106)
  halo.addColorStop(0, light ? '#b6d6ab25' : '#9de3b412')
  halo.addColorStop(1, '#8cd2a600')
  ctx.fillStyle = halo
  ctx.globalAlpha = .34 + .66 * p
  ctx.fillRect(0, 0, 240, 192)
  ctx.globalAlpha = 1

  ctx.lineCap = 'round'
  ctx.strokeStyle = bark
  ctx.globalAlpha = .56
  ctx.lineWidth = 1.55
  const root = smooth(clamp(p / .22))
  for (const direction of [-1, 1]) {
    ctx.beginPath()
    ctx.moveTo(121, 192 - 6 * root)
    ctx.quadraticCurveTo(121 + direction * root * 10, 190, 121 + direction * root * 24, 194)
    ctx.stroke()
  }
  ctx.globalAlpha = 1

  for (const entry of branches) {
    const grown = smooth(clamp((p - entry.start) / (entry.end - entry.start)))
    if (!grown) continue
    const steps = 16
    for (let i = 0; i < Math.ceil(grown * steps); i++) {
      const a = at(entry, i / steps)
      const b = at(entry, Math.min(grown, (i + 1) / steps))
      ctx.beginPath()
      ctx.moveTo(a.x, a.y)
      ctx.lineTo(b.x, b.y)
      ctx.lineWidth = entry.width * (1 - i / steps * .63)
      ctx.stroke()
    }
  }

  for (const leaf of leaves) {
    const grown = smooth(clamp((p - leaf.start) / Math.min(.095, 1 - leaf.start)))
    if (grown <= 0) continue
    ctx.globalAlpha = grown * (.48 + leaf.tone * .105)
    ctx.fillStyle = hues[leaf.tone]!
    ctx.beginPath()
    ctx.ellipse(leaf.point.x, leaf.point.y, leaf.size * grown, leaf.size * .37 * grown, leaf.angle, 0, Math.PI * 2)
    ctx.fill()
  }
  ctx.globalAlpha = 1
  if (p < .3) {
    const tip = at(trunk, smooth(clamp(p / .32)))
    ctx.fillStyle = hues[2]!
    ctx.beginPath()
    ctx.ellipse(tip.x, Math.min(189.8, tip.y), 2.6, 1.55, -.8, 0, Math.PI * 2)
    ctx.fill()
  }
}

watch(progress, render)
onMounted(() => {
  observer = new ResizeObserver(render)
  if (canvas.value) observer.observe(canvas.value)
  themeObserver = new MutationObserver(render)
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  render()
})
onUnmounted(() => { observer?.disconnect(); themeObserver?.disconnect() })
</script>

<template>
  <figure class="focus-tree" tabindex="0" :aria-label="t('Fokusbaum')" :aria-describedby="caption">
    <canvas ref="canvas" aria-hidden="true"></canvas>
    <figcaption :id="caption" role="tooltip">
      <strong>{{ percent }} {{ t('% vom Wochenpensum') }}</strong>
      <span>{{ summary }}</span>
    </figcaption>
  </figure>
</template>
