type Tone = 'bass' | 'pad' | 'keys' | 'pluck' | 'mallet'
type Drum = 'kick' | 'snare' | 'hat' | 'rim'
type Chord = readonly [bass: number, ...notes: number[]]
type Rhythm = readonly [sound: Drum, level: number, ...steps: number[]]
type BassNote = readonly [step: number, length: number, semitones?: number]
type Phrase = readonly [step: number, note: number, octave?: number]
type Song = {
  bpm: number
  beats: number
  bars: number
  swing: number
  cutoff: number
  chords: readonly Chord[]
  pad: number
  keys: Tone
  strikes: readonly number[]
  rhythm: readonly Rhythm[]
  fill?: readonly Rhythm[]
  bass: readonly BassNote[]
  lead: Tone
  phrases: readonly (readonly Phrase[])[]
  texture?: number
}

const songs = new Map<string, Song>([
  ['deep-house', {
    bpm: 119, beats: 4, bars: 12, swing: .12, cutoff: 3000,
    chords: [[42, 57, 61, 64, 68], [38, 54, 57, 61, 64], [45, 56, 59, 61, 64], [37, 56, 59, 64, 66]],
    pad: .022, keys: 'pluck', strikes: [2, 7, 11],
    rhythm: [['kick', .23, 0, 4, 8, 12], ['snare', .055, 4, 12], ['hat', .11, 2, 6, 10, 14], ['hat', .045, 5, 13, 15]],
    fill: [['rim', .062, 13, 15]], bass: [[2, 2], [6, 2], [9, 2.5], [14, 1.25, 12]],
    lead: 'keys', phrases: [[], [[5, 2, 1], [10, 1, 1]], [], [[3, 0, 1], [6, 2, 1], [15, 3]]],
  }],
  ['liquid-dnb', {
    bpm: 172, beats: 4, bars: 16, swing: .07, cutoff: 4100,
    chords: [[38, 53, 57, 60, 64], [34, 53, 57, 60, 62], [41, 53, 57, 60, 67], [36, 52, 55, 62, 65]],
    pad: .036, keys: 'keys', strikes: [0, 7],
    rhythm: [['kick', .21, 0, 10], ['snare', .12, 4, 12], ['hat', .089, 2, 6, 8, 14], ['hat', .04, 3, 7, 11, 15], ['snare', .036, 15]],
    fill: [['kick', .13, 7], ['snare', .04, 10, 14]], bass: [[0, 5], [6, 2.5], [10, 3], [14, 1.5, 7]],
    lead: 'mallet', phrases: [[[6, 3, 1]], [[3, 1, 1], [13, 2, 1]], [], [[2, 3, 1], [7, 2, 1], [11, 0, 1]]],
  }],
  ['lofi-rain', {
    bpm: 72, beats: 4, bars: 8, swing: .26, cutoff: 2350, texture: .09,
    chords: [[39, 54, 58, 61, 65], [44, 54, 59, 63, 68], [35, 54, 58, 61, 66], [42, 52, 56, 59, 63]],
    pad: .019, keys: 'keys', strikes: [0, 9],
    rhythm: [['kick', .18, 0, 9], ['rim', .105, 4, 12], ['hat', .044, 2, 6, 10, 14]],
    fill: [['rim', .047, 11, 15]], bass: [[0, 6], [9, 3], [13, 2, 7]],
    lead: 'mallet', phrases: [[[3, 2, 1], [13, 1, 1]], [[6, 1, 1], [9, 2, 1]], [[2, 3, 1], [7, 2, 1]], [[8, 0, 1]]],
  }],
  ['lofi-tape', {
    bpm: 86, beats: 4, bars: 8, swing: .27, cutoff: 2750, texture: .035,
    chords: [[41, 57, 60, 64, 67], [38, 53, 57, 60, 64], [43, 53, 58, 62, 69], [36, 52, 57, 58, 62]],
    pad: .012, keys: 'pluck', strikes: [0, 3, 10, 13],
    rhythm: [['kick', .21, 0, 6, 10], ['snare', .072, 4, 12], ['hat', .055, 1, 5, 7, 9, 13, 15]],
    fill: [['rim', .067, 7, 15]], bass: [[0, 3], [6, 2], [10, 2.75], [14, 1, 12]],
    lead: 'keys', phrases: [[], [[2, 2, 1], [5, 1, 1], [7, 0, 1]], [[3, 3, 1]], [[1, 2, 1], [8, 1, 1], [14, 0, 1]]],
  }],
  ['gaming-chilled', {
    bpm: 88, beats: 3, bars: 8, swing: .05, cutoff: 3500,
    chords: [[48, 60, 64, 67, 71], [45, 57, 60, 64, 67], [53, 60, 64, 65, 69], [55, 59, 62, 67, 69],
      [52, 59, 62, 64, 67], [45, 57, 60, 64, 71], [53, 57, 62, 65, 69], [55, 59, 62, 65, 67]],
    pad: .020, keys: 'pluck', strikes: [4, 8],
    rhythm: [['rim', .038, 4, 8]], bass: [[0, 5.5]], lead: 'mallet',
    phrases: [
      [[0, 1, 1], [3, 2, 1], [6, 3, 1], [10, 2, 1]], [[1, 1, 1], [5, 0, 1], [8, 2, 1]],
      [[0, 2, 1], [4, 3, 1], [7, 1, 1], [9, 0, 1]], [[2, 1, 1], [6, 3, 1]],
      [[0, 2, 1], [2, 1, 1], [5, 3, 1], [9, 2, 1]], [[1, 3, 1], [4, 2, 1], [8, 1, 1]],
      [[0, 1, 1], [3, 2, 1], [6, 3, 1], [8, 2, 1]], [[0, 1, 1], [4, 0, 1], [9, 2]],
    ],
  }],
])

const timbres: Record<Tone, { partials: number[]; attack: number }> = {
  bass: { partials: [0, 1, .1, .04], attack: .019 },
  pad: { partials: [0, 1, .24, .32, .10, .08], attack: .23 },
  keys: { partials: [0, 1, .38, .25, .12, .05], attack: .012 },
  pluck: { partials: [0, 1, .54, .35, .17, .13, .08], attack: .009 },
  mallet: { partials: [0, 1, .22, .05, .16], attack: .006 },
}

function renderSong(song: Song) {
  const sampleRate = 32_000
  const barSamples = Math.round(sampleRate * 60 / song.bpm * song.beats)
  const barLength = barSamples / sampleRate
  const stepLength = barLength / (song.beats * 4)
  // One bar of pre-roll supplies identical decay tails at both ends of the loop.
  const context = new OfflineAudioContext(2, (song.bars + 1) * barSamples, sampleRate)
  const master = context.createDynamicsCompressor()
  master.threshold.value = -12
  master.ratio.value = 2
  master.connect(context.destination)

  function band(type: BiquadFilterType, frequency: number, to: AudioNode = master) {
    const filter = context.createBiquadFilter()
    filter.type = type
    filter.frequency.value = frequency
    filter.Q.value = .52
    filter.connect(to)
    return filter
  }

  const tonal = band('lowpass', song.cutoff)
  const stereo = [-.32, .25, -.12, .38].map(pan => {
    const branch = context.createStereoPanner()
    branch.pan.value = pan
    branch.connect(tonal)
    return branch
  })
  const drumBuses = { snare: band('bandpass', 1950), hat: band('highpass', 5400), rim: band('bandpass', 2550) }
  const waves = new Map<Tone, PeriodicWave>()
  for (const [key, timbre] of Object.entries(timbres)) {
    const partials = new Float32Array(timbre.partials)
    waves.set(key as Tone, context.createPeriodicWave(new Float32Array(partials.length), partials))
  }
  const noise = context.createBuffer(1, sampleRate * 2, sampleRate)
  const samples = noise.getChannelData(0)
  let seed = 173382
  for (let i = 0; i < samples.length; i++) {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0
    samples[i] = seed / 2147483648 - 1
  }
  if (song.texture) {
    const bed = context.createBufferSource()
    bed.buffer = noise
    bed.loop = true
    const level = context.createGain()
    level.gain.value = song.texture
    bed.connect(level).connect(band('bandpass', 1700))
    bed.start()
  }

  function shape(source: AudioScheduledSourceNode, to: AudioNode, at: number, length: number, level: number, attack: number) {
    const gain = context.createGain()
    source.connect(gain).connect(to)
    gain.gain.setValueAtTime(.0001, at)
    gain.gain.exponentialRampToValueAtTime(level, at + Math.min(attack, length * .55))
    gain.gain.exponentialRampToValueAtTime(.0001, at + length)
    source.start(at)
    source.stop(at + length)
  }

  function tone(sound: Tone, midi: number, at: number, length: number, level: number, to: AudioNode = tonal) {
    const osc = context.createOscillator()
    osc.setPeriodicWave(waves.get(sound)!)
    osc.frequency.value = 440 * 2 ** ((midi - 69) / 12)
    shape(osc, to, at, length, level, timbres[sound].attack)
  }

  function drum(sound: Drum, at: number, level: number) {
    if (sound === 'kick') {
      const kick = context.createOscillator()
      kick.frequency.setValueAtTime(111, at)
      kick.frequency.exponentialRampToValueAtTime(43, at + .105)
      shape(kick, master, at, .19, level, .004)
      return
    }
    const hit = context.createBufferSource()
    hit.buffer = noise
    const decay = sound === 'hat' ? .062 : sound === 'rim' ? .072 : .145
    shape(hit, drumBuses[sound], at, decay, level, .003)
    if (sound === 'snare') tone('bass', 49, at, .085, level * .30, master)
  }

  for (let i = -1; i < song.bars; i++) {
    const bar = (i + song.bars) % song.bars
    const [root, ...chord] = song.chords[bar % song.chords.length]!
    const at = (step: number) => (i + 1) * barLength + (step + (step % 2 ? song.swing : 0)) * stepLength
    for (const [sound, level, ...steps] of song.rhythm) for (const step of steps) drum(sound, at(step), level)
    if (bar % 4 === 3) for (const [sound, level, ...steps] of song.fill ?? []) for (const step of steps) drum(sound, at(step), level)
    for (const [step, length, lift = 0] of song.bass) tone('bass', root + lift, at(step), length * stepLength, .13)
    chord.forEach((note, index) => {
      const bus = stereo[index % stereo.length]!
      tone('pad', note, at(0), barLength * 1.08, song.pad, bus)
      for (const step of song.strikes) tone(song.keys, note, at(step) + index * .014, stepLength * 4.4, .033, bus)
    })
    const line = song.phrases[bar % song.phrases.length]!
    for (const [step, degree, octave = 0] of line) {
      tone(song.lead, chord[degree]! + 12 * octave, at(step), stepLength * 6.1, .093, stereo[bar % stereo.length])
    }
  }
  return context.startRendering().then(buffer => ({ buffer, offset: barLength }))
}

const cache = new Map<string, ReturnType<typeof renderSong>>()

export function stationLoop(station: string) {
  const song = songs.get(station)
  if (!song) return undefined
  const cached = cache.get(station)
  if (cached) {
    cache.delete(station)
    cache.set(station, cached)
    return cached
  }
  const pending = renderSong(song).catch(error => {
    if (cache.get(station) === pending) cache.delete(station)
    throw error
  })
  cache.set(station, pending)
  if (cache.size > 2) cache.delete(cache.keys().next().value!)
  return pending
}
