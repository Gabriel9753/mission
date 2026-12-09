import { ideaImageNameKey } from './ideaMarkdown'

const imageSuffix = /\.(png|jpe?g|gif|webp)$/i
const extensions: Record<string, string> = {
  'image/png': '.png', 'image/jpeg': '.jpg', 'image/gif': '.gif', 'image/webp': '.webp',
}

export function isIdeaImage(file: File) {
  return !!extensions[file.type] || !file.type && imageSuffix.test(file.name)
}

export function namedIdeaImage(file: File, occupied: string[]) {
  const taken = new Set(occupied.map(ideaImageNameKey))
  const name = file.name.replaceAll('\\', '/').split('/').at(-1)?.normalize('NFC')
    .replace(/[\p{Cc}\[\]]/gu, '_').trim() || 'Bild'
  const extension = name.match(imageSuffix)?.[0] ?? extensions[file.type] ?? ''
  const stem = name.endsWith(extension) ? name.slice(0, -extension.length).trim() || 'Bild' : name
  const encoder = new TextEncoder()
  function candidate(suffix = '') {
    let prefix = ''
    for (const char of stem) {
      if (encoder.encode(prefix + char + suffix + extension).length > 180) break
      prefix += char
    }
    return prefix.trimEnd() + suffix + extension
  }
  let next = candidate()
  for (let index = 2; taken.has(ideaImageNameKey(next)); index++) next = candidate('-' + index)
  return next === file.name ? file : new File([file], next, { type: file.type, lastModified: file.lastModified })
}

export function ideaImageReference(name: string) {
  return '[[' + name.replace(/[\[\]\\]/g, '\\$&') + ']]'
}

export function insertIdeaImages(body: string, field: HTMLTextAreaElement | undefined, names: string[]) {
  const offset = field?.selectionStart ?? body.length
  const before = body.slice(0, offset)
  const after = body.slice(offset)
  const leading = !before || before.endsWith('\n\n') ? '' : before.endsWith('\n') ? '\n' : '\n\n'
  const trailing = after.startsWith('\n\n') ? '' : after.startsWith('\n') ? '\n' : '\n\n'
  const inserted = before + leading + names.map(ideaImageReference).join('\n\n') + trailing
  return { body: inserted + after, caret: inserted.length }
}
