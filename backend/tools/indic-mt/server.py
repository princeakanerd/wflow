"""IndicTrans2 translation between English and 22 Indian languages.

Serves AI4Bharat's distilled IndicTrans2 models (MIT licence) for the
backend's free-text notes (PEHLI_TRANSLATE_URL) [BFR-IND-03]. Indic-to-Indic
requests pivot through English. Translations are never used for clinical
values; the backend labels them machine-made and checks their numbers.

    POST /translate {"text": "...", "source": "ta-IN", "target": "hi-IN"} -> {"translation": "..."}

The weights are gated on Hugging Face: accept the terms and log in first.

    uv run --python 3.12 --with torch --with transformers --with sentencepiece \
        --with IndicTransToolkit tools/indic-mt/server.py --port 5059
"""

import argparse
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Lock

import torch
from IndicTransToolkit.processor import IndicProcessor
from transformers import AutoModelForSeq2SeqLM, AutoTokenizer

CODES = {"en-IN": "eng_Latn", "hi-IN": "hin_Deva", "bn-IN": "ben_Beng", "mr-IN": "mar_Deva", "ta-IN": "tam_Taml",
         "te-IN": "tel_Telu", "gu-IN": "guj_Gujr", "kn-IN": "kan_Knda", "ml-IN": "mal_Mlym", "pa-IN": "pan_Guru",
         "or-IN": "ory_Orya", "as-IN": "asm_Beng", "ur-IN": "urd_Arab"}
MODELS = {"en-indic": "ai4bharat/indictrans2-en-indic-dist-200M", "indic-en": "ai4bharat/indictrans2-indic-en-dist-200M"}

processor = IndicProcessor(inference=True)
loaded = {k: (AutoTokenizer.from_pretrained(m, trust_remote_code=True),
              AutoModelForSeq2SeqLM.from_pretrained(m, trust_remote_code=True).eval()) for k, m in MODELS.items()}
lock = Lock()


def run(direction, text, src, tgt):
    tok, model = loaded[direction]
    batch = processor.preprocess_batch([text], src_lang=src, tgt_lang=tgt)
    inputs = tok(batch, truncation=True, padding="longest", return_tensors="pt")
    with lock, torch.no_grad():
        out = model.generate(**inputs, num_beams=5, max_length=256)
    decoded = tok.batch_decode(out, skip_special_tokens=True, clean_up_tokenization_spaces=True)
    return processor.postprocess_batch(decoded, lang=tgt)[0]


def translate(text, source, target):
    src, tgt = CODES[source], CODES[target]
    if src == "eng_Latn":
        return run("en-indic", text, src, tgt)
    if tgt == "eng_Latn":
        return run("indic-en", text, src, tgt)
    return run("en-indic", run("indic-en", text, src, "eng_Latn"), "eng_Latn", tgt)


class Handler(BaseHTTPRequestHandler):
    def _reply(self, status, obj):
        body = json.dumps(obj, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        if self.path != "/translate":
            return self._reply(404, {"error": "not found"})
        try:
            req = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
            if req.get("source") not in CODES or req.get("target") not in CODES or not req.get("text", "").strip():
                return self._reply(400, {"error": "unsupported language or empty text"})
            return self._reply(200, {"translation": translate(req["text"], req["source"], req["target"])})
        except Exception as exc:  # report, never crash the server
            return self._reply(500, {"error": str(exc)})

    def log_message(self, *_):
        pass


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("--host", default="127.0.0.1")
    p.add_argument("--port", type=int, default=5059)
    a = p.parse_args()
    ThreadingHTTPServer((a.host, a.port), Handler).serve_forever()
