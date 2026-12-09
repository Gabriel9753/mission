import type { PomodoroSound } from '../../shared/planner'

const cues = {
  soft: { pitches: [523, 659], spacing: .19, length: .29, volume: .12, waveform: 'sine' },
  bell: { pitches: [784, 1047, 784], spacing: .19, length: .29, volume: .12, waveform: 'triangle' },
  wood: { pitches: [275, 220], spacing: .115, length: .11, volume: .14, waveform: 'triangle' },
  glass: { pitches: [880, 1175, 1479], spacing: .11, length: .36, volume: .075, waveform: 'sine' },
  chord: { pitches: [392, 494, 587], spacing: .035, length: .54, volume: .053, waveform: 'sine' },
} as const

export class PomodoroSignal {
  private context?: AudioContext

  async arm() {
    if (typeof AudioContext !== 'function') return
    const context = this.context ??= new AudioContext()
    if (context.state === 'suspended') await context.resume()
  }

  play(sound: PomodoroSound) {
    const context = this.context
    if (!context || context.state !== 'running' || sound === 'off') return
    const cue = cues[sound]
    const origin = context.currentTime
    for (const [index, frequency] of cue.pitches.entries()) {
      const start = origin + index * cue.spacing
      const end = start + cue.length
      const tone = context.createOscillator()
      const gain = context.createGain()
      tone.type = cue.waveform
      tone.frequency.value = frequency
      gain.gain.setValueAtTime(.001, start)
      gain.gain.exponentialRampToValueAtTime(cue.volume, start + .018)
      gain.gain.exponentialRampToValueAtTime(.001, end)
      tone.connect(gain).connect(context.destination)
      tone.start(start)
      tone.stop(end)
    }
  }

  close() { void this.context?.close().catch(() => {}) }
}
