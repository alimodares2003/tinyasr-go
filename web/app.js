const sampleRate = 16000
const maxBufferedBytes = 2 * sampleRate * Float32Array.BYTES_PER_ELEMENT

const button = document.querySelector('#toggle')
const label = button.querySelector('span')
const language = document.querySelector('#language')
const status = document.querySelector('#state')
const words = document.querySelector('#words')
const timer = document.querySelector('#timer')
const wave = document.querySelector('#wave')
const pen = wave.getContext('2d')
const levels = Array(120).fill(0)

function setupLanguages() {
  const names = {
    en: 'English',
    fa: 'Persian (فارسی)',
    ru: 'Russian (Русский)',
    uk: 'Ukrainian (Українська)',
    'ar-Levantine': 'Arabic (Levantine)',
    'ar-Gulf': 'Arabic (Gulf)',
    'ja-Hira': 'Japanese (Hiragana)',
    'ja-Kana': 'Japanese (Katakana)',
    'ku-Kurmanji': 'Kurdish (Kurmanji)',
    'ku-Sorani': 'Kurdish (Sorani)',
    'no-Bokmål': 'Norwegian (Bokmål)',
    'no-Nynorsk': 'Norwegian (Nynorsk)',
    'uz-Latin-Russian': 'Uzbek (Latin and Russian)',
    sr_latn: 'Serbian (Latin)',
  }

  const options = [...language.options]
  const selected = language.value
  for (const option of options) {
    const code = option.value
    try {
      option.text = names[code] || new Intl.DisplayNames(['en'], { type: 'language' }).of(code)
    } catch {
      option.text = code
    }
  }

  options.sort((a, b) => a.text.localeCompare(b.text, 'en'))
  language.replaceChildren(...options)
  language.value = selected

  try {
    const saved = localStorage.getItem('spokenLanguage')
    if ([...language.options].some(option => option.value === saved)) language.value = saved
  } catch {
    // The server default works when browser storage is disabled.
  }

  language.onchange = () => {
    try {
      localStorage.setItem('spokenLanguage', language.value)
    } catch {
      // The current selection still applies to this page.
    }
  }
}

function drawWave(level) {
  levels.shift()
  levels.push(level)
  pen.clearRect(0, 0, wave.width, wave.height)
  levels.forEach((peak, index) => {
    const height = Math.min(73, 3 + peak * 210)
    pen.fillStyle = peak ? '#315bea' : '#c1cfee'
    pen.beginPath()
    pen.roundRect(index * 12 + 3, 78 - height, 6, height * 2, 3)
    pen.fill()
  })
}

function updateTimer(samples) {
  const seconds = Math.floor(samples / sampleRate)
  timer.textContent = [Math.floor(seconds / 60), seconds % 60]
    .map(value => String(value).padStart(2, '0'))
    .join(':')
}

function wordText(list, hasPrefix) {
  let text = ''
  for (const word of list) {
    if ((hasPrefix || text) && !word.join) text += ' '
    text += word.text
  }
  return text
}

class Recording {
  committed = document.createTextNode('')
  draft = document.createElement('span')
  pending = []
  samples = 0

  async start() {
    button.disabled = true
    language.disabled = true
    status.textContent = 'Allow microphone access'

    try {
      if (!navigator.mediaDevices) throw Error('Open this page on localhost or HTTPS.')
      this.context = new AudioContext({ sampleRate })
      await this.context.resume()
      await this.context.audioWorklet.addModule('/mic.js')
      this.stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1 } })
      this.source = this.context.createMediaStreamSource(this.stream)
      this.node = new AudioWorkletNode(this.context, 'microphone', {
        channelCount: 1,
        channelCountMode: 'explicit',
      })
      this.node.onprocessorerror = () => this.finish('Audio capture failed. Try again.')
      this.node.port.onmessage = event => this.sendAudio(event.data)
      this.connect()
      // Keep the first syllables while the server loads a cold model.
      this.source.connect(this.node).connect(this.context.destination)
    } catch (error) {
      this.finish(error.name === 'NotAllowedError'
        ? 'Allow microphone access and try again.'
        : error.message)
    }
  }

  connect() {
    status.textContent = 'Starting recognition…'
    const url = new URL('/ws', location.href)
    url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
    url.searchParams.set('lang', language.value)
    this.socket = new WebSocket(url)
    this.timeout = setTimeout(() => this.finish('Connection timed out.'), 15000)
    this.socket.onclose = () => this.finish('Disconnected. Check the Go server.')
    this.socket.onmessage = event => this.receive(JSON.parse(event.data))
  }

  receive(message) {
    if (recording !== this) return
    if (message.error) return this.finish(message.error)
    if (message.type === 'ready') return this.listen()
    if (message.type === 'done') {
      this.draft.remove()
      return this.finish(this.committed.length ? 'Transcript complete' : 'No speech detected. Try again.')
    }

    for (const event of message) {
      if (event.type === 'commit') {
        this.committed.appendData(wordText(event.words, this.committed.length))
        this.draft.textContent = ''
      } else if (event.type === 'partial') {
        this.draft.textContent = wordText([...event.open, ...event.tail], this.committed.length)
      }
    }
    // Leave finalized text in place while the model revises its draft.
    if (!words.hasChildNodes() && (this.committed.length || this.draft.textContent)) {
      words.append(this.committed, this.draft)
    }
    words.scrollTop = words.scrollHeight
  }

  listen() {
    clearTimeout(this.timeout)
    levels.fill(0)
    drawWave(0)
    updateTimer(0)
    words.lang = language.value
    words.replaceChildren()
    status.textContent = 'Listening…'
    label.textContent = 'Stop recording'
    button.classList.add('recording')
    button.disabled = false
    this.stream.getAudioTracks()[0].onended = () => this.stop()
    const pending = this.pending
    this.pending = null
    for (const frame of pending) this.sendAudio(frame)
  }

  sendAudio(data) {
    if (recording !== this) return
    if (this.pending) {
      if ((this.pending.length + 1) * data.byteLength > maxBufferedBytes) {
        return this.finish('Recognition took too long to start. Try again.')
      }
      this.pending.push(data)
      return
    }
    if (this.socket.readyState !== WebSocket.OPEN) return
    // The worklet sends null after flushing its last partial frame.
    if (data === null) {
      this.socket.send('stop')
      this.releaseMicrophone()
      return
    }
    if (this.socket.bufferedAmount > maxBufferedBytes) {
      return this.finish('Connection too slow. Try again.')
    }
    this.socket.send(data)
    this.samples += data.length
    updateTimer(this.samples)
    drawWave(data.reduce((peak, sample) => Math.max(peak, Math.abs(sample)), 0))
  }

  stop() {
    if (button.disabled || recording !== this) return
    button.disabled = true
    status.textContent = 'Finishing…'
    this.timeout = setTimeout(() => this.finish('Final result timed out.'), 30000)
    this.node.port.postMessage('flush')
  }

  releaseMicrophone() {
    this.stream?.getTracks().forEach(track => track.stop())
    if (this.context && this.context.state !== 'closed') this.context.close()
  }

  finish(message) {
    if (recording !== this) return
    recording = null
    clearTimeout(this.timeout)
    this.releaseMicrophone()
    this.socket?.close()
    language.disabled = false
    button.disabled = false
    button.classList.remove('recording')
    label.textContent = 'Start recording'
    status.textContent = message
  }
}

let recording = null
setupLanguages()
drawWave(0)

button.onclick = () => {
  if (recording) return recording.stop()
  recording = new Recording()
  recording.start()
}
