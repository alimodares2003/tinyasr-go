class Microphone extends AudioWorkletProcessor {
  constructor() {
    super()
    this.samples = new Float32Array(640) // 40 ms at 16 kHz
    this.used = 0
    this.port.onmessage = () => {
      this.stopped = true
      if (this.used) this.port.postMessage(this.samples.slice(0, this.used))
      this.port.postMessage(null)
    }
  }

  process(inputs) {
    if (this.stopped) return false
    const input = inputs[0][0]
    if (!input) return true
    for (const sample of input) {
      this.samples[this.used++] = Math.max(-1, Math.min(1, sample))
      if (this.used === this.samples.length) {
        this.port.postMessage(this.samples)
        this.used = 0
      }
    }
    return true
  }
}
registerProcessor('microphone', Microphone)
