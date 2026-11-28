"""Indic Parler-TTS behind the Piper HTTP protocol.

Serves AI4Bharat's Indic Parler-TTS (Apache-2.0; as, bn, gu, hi, kn, ml, mr,
or, pa, ta, te, ur and more) so the backend's Piper adapter uses it as the
"indic" voice (PEHLI_INDIC_TTS_URL) [BFR-IND-02]. Voices are named by
locale ("te-IN"), so the backend needs no voice table.

    POST /synthesize {"text": "...", "voice": "te-IN"} -> audio/wav
    GET  /voices -> {"te-IN": {...}, ...}

The weights are gated on Hugging Face: accept the terms and log in first.

    uv run --python 3.12 --with torch --with transformers --with soundfile \
        --with git+https://github.com/huggingface/parler-tts.git \
        tools/indic-tts/server.py --port 5058
"""

import argparse
import io
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Lock

import soundfile as sf
import torch
from parler_tts import ParlerTTSForConditionalGeneration
from transformers import AutoTokenizer

MODEL_ID = "ai4bharat/indic-parler-tts"
VOICES = ["as-IN", "bn-IN", "gu-IN", "hi-IN", "kn-IN", "ml-IN", "mr-IN", "or-IN", "pa-IN", "ta-IN", "te-IN", "ur-IN", "en-IN"]
# One calm, clear description for every language: bedside read-backs should
# sound the same whichever language the nurse uses.
DESCRIPTION = ("A female speaker delivers calm, clear speech at a moderate pace. "
               "The recording is of very high quality, with the voice sounding close up.")

device = "cuda:0" if torch.cuda.is_available() else "cpu"
model = ParlerTTSForConditionalGeneration.from_pretrained(MODEL_ID).to(device)
tokenizer = AutoTokenizer.from_pretrained(MODEL_ID)
description_tokenizer = AutoTokenizer.from_pretrained(model.config.text_encoder._name_or_path)
lock = Lock()


def synthesize(text):
    with lock, torch.no_grad():
        desc = description_tokenizer(DESCRIPTION, return_tensors="pt").to(device)
        prompt = tokenizer(text, return_tensors="pt").to(device)
        torch.manual_seed(0)
        audio = model.generate(input_ids=desc.input_ids, attention_mask=desc.attention_mask,
                               prompt_input_ids=prompt.input_ids, prompt_attention_mask=prompt.attention_mask)
    buf = io.BytesIO()
    sf.write(buf, audio.cpu().numpy().squeeze(), model.config.sampling_rate, format="WAV", subtype="PCM_16")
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
            return self._reply(200, json.dumps({v: {"model": MODEL_ID} for v in VOICES}).encode(), "application/json")
        self._reply(404, b"not found", "text/plain")

    def do_POST(self):
        if self.path != "/synthesize":
            return self._reply(404, b"not found", "text/plain")
        try:
            req = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
            if req.get("voice") not in VOICES or not req.get("text", "").strip():
                return self._reply(400, b"unknown voice or empty text", "text/plain")
            wav = synthesize(req["text"])
        except Exception as exc:  # report, never crash the server
            return self._reply(500, str(exc).encode(), "text/plain")
        self._reply(200, wav, "audio/wav")

    def log_message(self, *_):
        pass


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("--host", default="127.0.0.1")
    p.add_argument("--port", type=int, default=5058)
    a = p.parse_args()
    ThreadingHTTPServer((a.host, a.port), Handler).serve_forever()
