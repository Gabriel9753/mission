// Keep the original spelling searchable alongside common German transliterations.
function plain(value: string) {
  return value.toLowerCase().replace(/ß/g, 'ss').normalize('NFD').replace(/\p{M}/gu, '')
}

export function textFilter(query: string) {
  if (!query.trim()) return () => true
  const words = plain(query.trim()).split(/\s+/)
  return (value: string) => {
    const text = plain(value)
    if (words.every(word => text.includes(word))) return true
    if (!/[äöü]/i.test(value)) return false
    const expanded = plain(value.replace(/[äöü]/gi, '$&e'))
    return words.every(word => text.includes(word) || expanded.includes(word))
  }
}
