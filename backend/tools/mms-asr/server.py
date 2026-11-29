"""Meta MMS-1B speech recognition behind the OpenAI transcription API.

Recognises the languages Whisper cannot (Odia) or recognises poorly
(Punjabi, Assamese), so the backend's OpenAI-compatible adapter
uses it as the "mms" engine for them (PEHLI_MMS_ASR_URL).

    POST /v1/audio/transcriptions  multipart: file, language (ISO 639-1), response_format
    GET  /health

facebook/mms-1b-all is ungated but licensed CC-BY-NC 4.0: demonstrations
only, never a commercial deployment. One model serves every language
through small per-language adapters.

    uv run --python 3.12 --with torch --with torchaudio --with transformers \
        --with fastapi --with uvicorn --with python-multipart --with soundfile \
        tools/mms-asr/server.py --port 5058
"""

import argparse
import io
import threading

import soundfile as sf
import torch
import torchaudio
import uvicorn
from fastapi import FastAPI, File, Form, HTTPException, UploadFile
from transformers import AutoProcessor, Wav2Vec2ForCTC

MODEL_ID = "facebook/mms-1b-all"
# ISO 639-1 (as the backend sends it) to the MMS adapter's ISO 639-3 code.
# Sindhi is left to Whisper: the MMS Sindhi adapter writes Latin letters,
# not the Sindhi script the grammar reads.
LANGS = {"pa": "pan", "or": "ory", "as": "asm"}

app = FastAPI()
state = {"model": None, "processor": None, "lang": None}
lock = threading.Lock()


@app.on_event("startup")
def load():
    state["processor"] = AutoProcessor.from_pretrained(MODEL_ID)
    state["model"] = Wav2Vec2ForCTC.from_pretrained(MODEL_ID)
    state["model"].eval()


@app.get("/health")
def health():
    return {"status": "ok" if state["model"] is not None else "loading", "model": MODEL_ID, "languages": sorted(LANGS)}


@app.post("/v1/audio/transcriptions")
async def transcribe(file: UploadFile = File(...), language: str = Form(""), response_format: str = Form("json"),
                     model_name: str = Form("", alias="model")):
    code = LANGS.get(language)
    if code is None:
        raise HTTPException(400, f"language must be one of {sorted(LANGS)}")
    data, rate = sf.read(io.BytesIO(await file.read()), dtype="float32", always_2d=True)
    wav = torch.from_numpy(data.T).mean(dim=0)
    if rate != 16000:
        wav = torchaudio.functional.resample(wav, rate, 16000)
    with lock:  # the adapter is swapped per language; one request at a time
        if state["lang"] != code:
            state["processor"].tokenizer.set_target_lang(code)
            state["model"].load_adapter(code)
            state["lang"] = code
        inputs = state["processor"](wav.numpy(), sampling_rate=16000, return_tensors="pt")
        with torch.no_grad():
            logits = state["model"](**inputs).logits
        ids = torch.argmax(logits, dim=-1)[0]
        text = state["processor"].decode(ids)
    duration = wav.shape[0] / 16000
    if response_format == "verbose_json":
        # CTC gives no calibrated confidence: the backend reads every value back.
        return {"text": text, "language": language, "duration": duration, "segments": []}
    return {"text": text}


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("--host", default="127.0.0.1")
    p.add_argument("--port", type=int, default=5058)
    a = p.parse_args()
    uvicorn.run(app, host=a.host, port=a.port)
