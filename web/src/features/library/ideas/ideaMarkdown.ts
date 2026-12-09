import MarkdownIt, { type Env, type Token } from 'markdown-it'

export type InlineImage = { key: string; name: string; url: string }

export const ideaTextColors = [
  { id: 'rot', label: 'Rot' },
  { id: 'orange', label: 'Orange' },
  { id: 'gruen', label: 'Grün' },
  { id: 'blau', label: 'Blau' },
  { id: 'violett', label: 'Violett' },
] as const

type RenderEnvironment = Env & {
  images: readonly InlineImage[]
  imageKeys: Set<string>
}

export type RenderedIdeaText = {
  html: string
  references: Set<string>
}

export function ideaImageNameKey(name: string) {
  return name.trim().toLowerCase().normalize('NFC')
}

const markdown = new MarkdownIt({ html: false, breaks: true, linkify: false })
const imageReference = /^\[\[((?:\\[\[\]\\]|[^\[\]\\\r\n])+)\]\]/
const colorReference = /^\{(rot|orange|gruen|blau|violett):((?:\\[^\n]|[^}\\\n])+)\}/

markdown.inline.ruler.before('link', 'idea_image_reference', (state, silent) => {
  if (!state.src.startsWith('[[', state.pos)) return false
  const match = imageReference.exec(state.src.slice(state.pos, state.posMax))
  if (!match) return false
  if (!silent) {
    const name = ideaImageNameKey(match[1]!.replace(/\\([\[\]\\])/g, '$1'))
    const image = (state.env as RenderEnvironment).images.find(candidate => ideaImageNameKey(candidate.name) === name)
    if (image) state.push('image', 'img', 0).attrSet('src', 'mission-image:' + image.key)
    else state.pending += match[0]
  }
  state.pos += match[0].length
  return true
})

markdown.inline.ruler.before('link', 'idea_text_color', (state, silent) => {
  if (state.src[state.pos] !== '{') return false
  const match = colorReference.exec(state.src.slice(state.pos, state.posMax))
  if (!match) return false
  const end = state.pos + match[0].length
  if (!silent) {
    const limit = state.posMax
    state.push('idea_color_open', 'span', 1).attrSet('class', 'idea-color-' + match[1])
    state.pos = end - match[2]!.length - 1
    state.posMax = end - 1
    state.md.inline.tokenize(state)
    state.push('idea_color_close', 'span', -1)
    state.posMax = limit
  }
  state.pos = end
  return true
})

function withinLink(tokens: Token[], index: number) {
  for (let cursor = index - 1; cursor >= 0; cursor--) {
    if (tokens[cursor]?.type === 'link_open') return true
    if (tokens[cursor]?.type === 'link_close') return false
  }
  return false
}

markdown.renderer.rules.image = (tokens, index, _, environment) => {
  const source = tokens[index]?.attrGet('src') ?? ''
  const { images, imageKeys } = environment as RenderEnvironment
  const image = images.find(candidate => source === 'mission-image:' + candidate.key)
  if (!image) return ''
  const stored = /^\/api\/v1\/ideas\/files\/\d+$/.test(image.url)
  if (!stored && !image.url.startsWith('blob:')) return ''
  imageKeys.add(image.key)
  const escape = markdown.utils.escapeHtml
  const url = escape(image.url)
  const alt = escape(image.name)
  const markup = '<img class="idea-inline-image" src="' + url + '" alt="' + alt + '" loading="lazy" decoding="async">'
  return stored && !withinLink(tokens, index) ? '<a href="' + url + '" target="_blank" rel="noopener">' + markup + '</a>' : markup
}

export function renderIdeaText(text: string, images: readonly InlineImage[] = []): RenderedIdeaText {
  const references = new Set<string>()
  return { html: markdown.render(text, { images, imageKeys: references }), references }
}

