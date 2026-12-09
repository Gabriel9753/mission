import { stationLoop } from './focusMusic'

const liveStations = [
  { id: 'live-deep-house', label: 'Deep House Radio · DHR', url: 'https://deephouse-radio.com/api/stream/free' },
  { id: 'live-bassdrive', label: 'Drum & Bass · Bassdrive', url: 'https://ice.bassdrive.net/stream' },
  { id: 'live-lofi', label: 'Lofi · LoFi Radio 24/7', url: 'https://stream.zeno.fm/0r0xa792kwzuv' },
] as const

const stationGroups = [
  { label: 'Live-Radio', stations: liveStations },
  { label: 'Lofi', stations: [
    { id: 'lofi-dusk', label: 'Lofi · Dämmerung' },
    { id: 'lofi-study', label: 'Lofi · Nachtstudio' },
    { id: 'lofi-rain', label: 'Lofi · Regen am Fenster' },
    { id: 'lofi-tape', label: 'Lofi · Kassettenwärme' },
  ] },
  { label: 'Elektronisch', stations: [
    { id: 'deep-house', label: 'Deep House' },
    { id: 'liquid-dnb', label: 'Liquid Drum & Bass' },
  ] },
  { label: 'Gaming', stations: [{ id: 'gaming-chilled', label: 'Gaming Chilled · Dorfmorgen' }] },
  { label: 'Rauschen', stations: [
    { id: 'brown', label: 'Brown Noise' },
    { id: 'pink', label: 'Pink Noise' },
    { id: 'white', label: 'White Noise' },
  ] },
] as const
export { stationGroups }

function noise(context: AudioContext, kind: string) {
  const buffer = context.createBuffer(1, context.sampleRate * 5, context.sampleRate)
  const wave = buffer.getChannelData(0)
  let low = 0
  let mid = 0
  let high = 0
  let brown = 0
  for (let i = 0; i < wave.length; i++) {
    const white = Math.random() * 2 - 1
    if (kind === 'brown') {
      brown = (brown + .022 * white) / 1.022
      wave[i] = brown * 3.2
    } else if (kind === 'pink') {
      low = .997 * low + white * .024
      mid = .959 * mid + white * .071
      high = .57 * high + white * .19
      wave[i] = (low + mid + high + white * .14) * .56
    } else wave[i] = white * .37
  }
  for (let i = 0; i < 128; i++) wave[i] = wave[wave.length - 1]! * (1 - i / 128) + wave[i]! * i / 128
  return buffer
}

const haze = [[57, 60, 64, 67], [53, 57, 60, 64], [60, 64, 67, 71], [55, 59, 62, 69]]
const studio = [[50, 53, 57, 60], [55, 58, 62, 65], [48, 52, 55, 59], [57, 60, 64, 67]]

export class FocusAudio {
  private context?: AudioContext
  private volumeNode?: GainNode
  private channel?: GainNode
  private scheduler?: ReturnType<typeof setInterval>
  private stream?: HTMLAudioElement

  async play(kind: string, volume: number, disconnected: () => void) {
    this.silence()
    const live = liveStations.find(station => station.id === kind)
    if (live) {
      const stream = new Audio()
      this.stream = stream
      stream.onerror = disconnected
      stream.src = live.url
      this.setVolume(volume)
      await stream.play()
      return
    }
    const context = this.context ??= new AudioContext()
    if (!this.volumeNode) {
      this.volumeNode = context.createGain()
      this.volumeNode.gain.value = 0
      this.volumeNode.connect(context.destination)
    }
    const channel = context.createGain()
    channel.gain.value = 0
    channel.connect(this.volumeNode)
    this.channel = channel
    this.setVolume(volume)
    await context.resume()
    if (this.channel !== channel) return
    const program = stationLoop(kind)
    if (program) {
      try {
        const track = await program
        if (this.channel !== channel) return
        channel.gain.setTargetAtTime(1, context.currentTime, .065)
        this.playLoop(context, channel, track.buffer, 1, track.offset)
      } catch (error) {
        if (this.channel === channel) throw error
      }
      return
    }
    channel.gain.setTargetAtTime(1, context.currentTime, .065)
    const lofi = kind === 'lofi-dusk' || kind === 'lofi-study'
    this.playLoop(context, channel, noise(context, lofi ? 'pink' : kind), lofi ? .027 : 1)
    if (lofi) this.loop(context, channel, kind === 'lofi-study')
  }

  private playLoop(context: AudioContext, channel: GainNode, buffer: AudioBuffer, gain: number, offset = 0) {
    const bed = context.createBufferSource()
    const bedLevel = context.createGain()
    bed.buffer = buffer
    bed.loop = true
    bed.loopStart = offset
    bedLevel.gain.value = gain
    bed.connect(bedLevel).connect(channel)
    bed.start(0, offset)
    channel.addEventListener('silence', () => bed.stop(context.currentTime + .18), { once: true })
  }

  private loop(context: AudioContext, output: GainNode, study: boolean) {
    const filter = context.createBiquadFilter()
    filter.type = 'lowpass'
    filter.frequency.value = study ? 2600 : 1800
    filter.connect(output)
    const progression = study ? studio : haze
    const beat = 60 / (study ? 79 : 68)
    const hats = noise(context, 'white')
    let step = 0
    let next = context.currentTime + .06
    const schedule = () => {
      if (next < context.currentTime) next = context.currentTime + .025
      while (next < context.currentTime + .15) {
        const slot = step % 16
        const chord = progression[Math.floor(step / 16) % progression.length]!
        if (slot === 0) chord.forEach((note, i) => this.tone(context, filter, note, next + i * .022, beat * 3.5, .032, 'triangle'))
        if (slot === 0 || slot === 10) this.tone(context, filter, chord[0]! - 12, next, beat * 1.55, .11, 'sine')
        if ([2, 7, 11, 14].includes(slot) && (step % 7 !== 4)) {
          const note = chord[(slot + Math.floor(step / 16)) % chord.length]! + 12
          this.tone(context, filter, note, next, beat * (slot === 14 ? 1.2 : .78), study ? .05 : .039, 'sine')
        }
        if (slot === 0 || slot === 8 || (study && slot === 6)) {
          const kick = context.createOscillator()
          kick.frequency.setValueAtTime(106, next)
          kick.frequency.exponentialRampToValueAtTime(41, next + .15)
          this.envelope(context, output, kick, next, .23, .25)
        }
        if (slot === 4 || slot === 12 || slot % 2 === 0) {
          const tap = context.createBufferSource()
          tap.buffer = hats
          const backbeat = slot === 4 || slot === 12
          this.envelope(context, filter, tap, next, backbeat ? .12 : .032, backbeat ? .14 : .038)
        }
        next += beat * (slot % 2 === 0 ? .295 : .205)
        step++
      }
    }
    schedule()
    this.scheduler = setInterval(schedule, 45)
  }

  private tone(context: AudioContext, to: AudioNode, note: number, start: number, length: number, level: number, type: OscillatorType) {
    const tone = context.createOscillator()
    tone.type = type
    tone.frequency.value = 440 * 2 ** ((note - 69) / 12)
    this.envelope(context, to, tone, start, length, level)
  }

  private envelope(context: AudioContext, to: AudioNode, source: AudioScheduledSourceNode, start: number, length: number, level: number) {
    const gain = context.createGain()
    source.connect(gain).connect(to)
    gain.gain.setValueAtTime(.0001, start)
    gain.gain.exponentialRampToValueAtTime(level, start + .014)
    gain.gain.exponentialRampToValueAtTime(.0001, start + length)
    source.start(start)
    source.stop(start + length)
    source.onended = () => gain.disconnect()
  }

  setVolume(volume: number) {
    const level = (volume / 100) ** 1.45 * .85
    if (this.stream) this.stream.volume = level
    if (this.context && this.volumeNode) this.volumeNode.gain.setTargetAtTime(level, this.context.currentTime, .04)
  }

  silence() {
    const stream = this.stream
    this.stream = undefined
    if (stream) {
      stream.onerror = null
      stream.pause()
      stream.removeAttribute('src')
      stream.load()
    }
    clearInterval(this.scheduler)
    const channel = this.channel
    const context = this.context
    this.channel = undefined
    if (!channel || !context) return
    channel.gain.setTargetAtTime(0, context.currentTime, .034)
    channel.dispatchEvent(new Event('silence'))
    setTimeout(() => channel.disconnect(), 220)
  }

  close() {
    this.silence()
    if (this.context) void this.context.close().catch(() => {})
  }
}
