"""whisper.cpp's /inference endpoint, served from Python.

For machines where the whisper.cpp release binaries cannot be installed (for
example Windows behind a network that blocks GitHub release downloads), this
serves the same ggml model through pywhispercpp, which ships Windows wheels on
PyPI. The backend talks to it exactly as to whisper-server (PEHLI_WHISPER_URL):

    POST /inference   multipart: file (16 kHz mono WAV), language, prompt,
                      temperature, response_format=verbose_json
    GET  /health      -> {"status": "ok"}

    pip install pywhispercpp numpy
    python tools/whisper-py/server.py -m models/ggml-large-v3-turbo-q5_0.bin --port 8178

Only WAV input is decoded (the web app records 16 kHz WAV); other formats get
a 415 so the backend falls back to the browser recogniser.
"""

import argparse
import io
import json
import math
import os
import wave
from email.parser import BytesParser
from email.policy import HTTP
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Lock

import numpy as np
from pywhispercpp.model import Model

SAMPLE_RATE = 16000
_model = None
_lock = Lock()


def read_wav(data):
    """Decodes a PCM WAV into 16 kHz mono float32, resampling linearly."""
    with wave.open(io.BytesIO(data)) as w:
        channels, width, rate = w.getnchannels(), w.getsampwidth(), w.getframerate()
        frames = w.readframes(w.getnframes())
    if width != 2:
        raise ValueError("only 16-bit PCM WAV is supported")
    pcm = np.frombuffer(frames, dtype="<i2").astype(np.float32) / 32768.0
    if channels > 1:
        pcm = pcm.reshape(-1, channels).mean(axis=1)
    if rate != SAMPLE_RATE and len(pcm):
        n = int(round(len(pcm) * SAMPLE_RATE / rate))
        pcm = np.interp(np.linspace(0, len(pcm) - 1, n), np.arange(len(pcm)), pcm).astype(np.float32)
    return pcm


def parse_form(content_type, body):
    """Returns {name: bytes} for a multipart/form-data body."""
    msg = BytesParser(policy=HTTP).parsebytes(b"Content-Type: " + content_type.encode() + b"\r\n\r\n" + body)
    fields = {}
    for part in msg.iter_parts():
        name = part.get_param("name", header="content-disposition")
        if name:
            fields[name] = part.get_payload(decode=True) or b""
    return fields


def transcribe(audio, language, prompt):
    params = {"temperature": 0.0, "print_progress": False, "print_realtime": False}
    if prompt:
        params["initial_prompt"] = prompt
    with _lock:
        if language in ("", "auto"):
            (language, _), _ = _model.auto_detect_language(audio)
        segments = _model.transcribe(audio, language=language, extract_probability=True, **params)
    out, logprobs = [], []
    for s in segments:
        p = s.probability
        avg = math.log(p) if p and not math.isnan(p) and p > 0 else None
        if avg is not None:
            logprobs.append(avg)
        out.append({"start": s.t0 / 100, "end": s.t1 / 100, "text": s.text, "avg_logprob": avg})
    return {
        "text": "".join(s["text"] for s in out).strip(),
        "language": language,
        "duration": len(audio) / SAMPLE_RATE,
        "segments": out,
    }


class Handler(BaseHTTPRequestHandler):
    def reply(self, code, payload):
        body = json.dumps(payload, ensure_ascii=False).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path in ("/", "/health"):
            self.reply(200, {"status": "ok"})
        else:
            self.reply(404, {"error": "not found"})

    def do_POST(self):
        if self.path != "/inference":
            return self.reply(404, {"error": "not found"})
        length = int(self.headers.get("Content-Length", 0))
        if length <= 0 or length > 25 * 1024 * 1024:
            return self.reply(413, {"error": "audio too large or empty"})
        body = self.rfile.read(length)
        try:
            form = parse_form(self.headers.get("Content-Type", ""), body)
            audio = read_wav(form["file"])
        except (KeyError, ValueError, wave.Error, EOFError) as e:
            return self.reply(415, {"error": f"unsupported audio: {e}"})
        language = form.get("language", b"auto").decode().strip() or "auto"
        prompt = form.get("prompt", b"").decode().strip()
        try:
            self.reply(200, transcribe(audio, language, prompt))
        except Exception as e:  # surfaced to the backend as a provider error
            self.reply(500, {"error": str(e)})

    def log_message(self, fmt, *args):
        pass


def main():
    global _model
    ap = argparse.ArgumentParser()
    ap.add_argument("-m", "--model", required=True)
    ap.add_argument("--host", default="127.0.0.1")
    ap.add_argument("--port", type=int, default=8178)
    ap.add_argument("-t", "--threads", type=int, default=max(1, (os.cpu_count() or 4) - 1))
    args = ap.parse_args()
    _model = Model(args.model, n_threads=args.threads, redirect_whispercpp_logs_to=None)
    print(f"whisper ready on http://{args.host}:{args.port}", flush=True)
    ThreadingHTTPServer((args.host, args.port), Handler).serve_forever()


if __name__ == "__main__":
    main()
