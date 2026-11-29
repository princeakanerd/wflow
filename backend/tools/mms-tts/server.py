"""Evaluation-only speech synthesiser for Marathi, Bengali and Tamil.

Serves Meta's MMS-TTS VITS models (facebook/mms-tts-mar, -ben, -tam) over the
same HTTP protocol as the Piper server, so cmd/lang-eval can use either:

    POST /synthesize {"text": "...", "voice": "mms-tts-mar"} -> audio/wav
    GET  /voices -> {"mms-tts-mar": {...}, ...}

The models are licensed CC-BY-NC 4.0 (non-commercial). They generate test
audio for the release gate and, only when PEHLI_MMS_TTS_URL is set, speak
Punjabi, Assamese and Odia in a demonstration (native-speaker voices where
the alternative is eSpeak). MMS has no Sindhi voice. A commercial
deployment must not set it.

    uv run --python 3.12 --with torch --with transformers --with scipy \
        tools/mms-tts/server.py --port 5056
"""

import argparse
import io
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Lock

import scipy.io.wavfile
import torch
from transformers import AutoTokenizer, VitsModel

# Evaluation voices, and the opt-in demo voices for the four languages that
# otherwise only have eSpeak (Punjabi, Assamese, Odia, Sindhi).
VOICES = ["mms-tts-mar", "mms-tts-ben", "mms-tts-tam", "mms-tts-pan", "mms-tts-asm", "mms-tts-ory"]
_models = {}
_lock = Lock()


def model(voice):
    with _lock:
        if voice not in _models:
            name = "facebook/" + voice
            _models[voice] = (VitsModel.from_pretrained(name), AutoTokenizer.from_pretrained(name))
        return _models[voice]


def synthesize(voice, text, speaking_rate):
    vits, tokenizer = model(voice)
    inputs = tokenizer(text, return_tensors="pt")
    vits.speaking_rate = speaking_rate
    torch.manual_seed(0)  # VITS samples noise; fix it so audio is reproducible
    with torch.no_grad():
        audio = vits(**inputs).waveform[0].numpy()
    pcm = (audio.clip(-1, 1) * 32767).astype("int16")
    buf = io.BytesIO()
    scipy.io.wavfile.write(buf, vits.config.sampling_rate, pcm)
    return buf.getvalue()


class Handler(BaseHTTPRequestHandler):
    def _reply(self, status, body, kind):
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/voices":
            self._reply(200, json.dumps({v: {"license": "CC-BY-NC-4.0"} for v in VOICES}).encode(), "application/json")
        else:
            self._reply(404, b"not found", "text/plain")

    def do_POST(self):
        if self.path != "/synthesize":
            return self._reply(404, b"not found", "text/plain")
        try:
            req = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
            voice = req.get("voice", "")
            if voice not in VOICES or not req.get("text", "").strip():
                return self._reply(400, b"unknown voice or empty text", "text/plain")
            wav = synthesize(voice, req["text"], float(req.get("length_scale_inverse", 1.0)))
        except Exception as exc:  # report, never crash the server
            return self._reply(500, str(exc).encode(), "text/plain")
        self._reply(200, wav, "audio/wav")

    def log_message(self, *_):
        pass


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=5056)
    args = parser.parse_args()
    ThreadingHTTPServer((args.host, args.port), Handler).serve_forever()
