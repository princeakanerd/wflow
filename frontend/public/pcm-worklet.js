// AudioWorklet: downsample the microphone to 16 kHz mono 16-bit PCM and post
// 100 ms frames, the format the voice stream expects (pcm_s16le_mono). Each
// output sample averages the input samples it spans (a simple low-pass
// before decimation). It also reports the frame's peak level for the UI.
class PCMDownsampler extends AudioWorkletProcessor {
  constructor() {
    super();
    this.ratio = sampleRate / 16000; // input samples per output sample
    this.pos = 0; // fractional read position within the next block
    this.frame = new Int16Array(1600);
    this.filled = 0;
    this.peak = 0;
  }

  process(inputs) {
    const ch = inputs[0] && inputs[0][0];
    if (!ch) return true;
    let pos = this.pos;
    while (pos < ch.length) {
      const from = Math.floor(pos);
      const to = Math.min(ch.length, Math.max(from + 1, Math.floor(pos + this.ratio)));
      let sum = 0;
      for (let i = from; i < to; i++) sum += ch[i];
      const v = Math.max(-1, Math.min(1, sum / (to - from)));
      if (Math.abs(v) > this.peak) this.peak = Math.abs(v);
      this.frame[this.filled++] = v < 0 ? v * 0x8000 : v * 0x7fff;
      if (this.filled === this.frame.length) {
        this.port.postMessage({ pcm: this.frame.buffer, level: this.peak }, [this.frame.buffer]);
        this.frame = new Int16Array(1600);
        this.filled = 0;
        this.peak = 0;
      }
      pos += this.ratio;
    }
    this.pos = pos - ch.length;
    return true;
  }
}

registerProcessor('pcm-downsampler', PCMDownsampler);
