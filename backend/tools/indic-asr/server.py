"""IndicConformer speech recognition behind the OpenAI transcription API.

Serves AI4Bharat's IndicConformer-600M-multilingual (MIT licence; all 22
scheduled Indian languages) so the backend's OpenAI-compatible adapter uses
it as the "indic" engine (PEHLI_INDIC_ASR_URL) [BFR-IND-01].

    POST /v1/audio/transcriptions  multipart: file, language (ISO 639-1), response_format
    GET  /health

The weights are gated on Hugging Face: accept the model's terms, then run
`huggingface-cli login` (or set HF_TOKEN) before the first start.

    uv run --python 3.12 --with torch --with torchaudio --with transformers \
        --with onnxruntime --with fastapi --with uvicorn --with python-multipart \
        --with soundfile tools/indic-asr/server.py --port 5057
"""

import argparse
import io

import soundfile as sf
import torch
import torchaudio
import uvicorn
from fastapi import FastAPI, File, Form, HTTPException, UploadFile
from transformers import AutoModel

MODEL_ID = "ai4bharat/indic-conformer-600m-multilingual"
LANGS = {"as", "bn", "brx", "doi", "gu", "hi", "kn", "kok", "ks", "mai", "ml", "mni", "mr", "ne", "or", "pa", "sa", "sat", "sd", "ta", "te", "ur"}

app = FastAPI()
model = None


@app.on_event("startup")
def load():
    global model
    model = AutoModel.from_pretrained(MODEL_ID, trust_remote_code=True)


@app.get("/health")
def health():
    return {"status": "ok" if model is not None else "loading", "model": MODEL_ID}


@app.post("/v1/audio/transcriptions")
async def transcribe(file: UploadFile = File(...), language: str = Form(""), response_format: str = Form("json"),
                     model_name: str = Form("", alias="model")):
    if language not in LANGS:
        # Automatic detection is not part of IndicConformer; the backend
        # falls back to Whisper for "auto".
        raise HTTPException(400, f"language must be one of {sorted(LANGS)}")
    data, rate = sf.read(io.BytesIO(await file.read()), dtype="float32", always_2d=True)
    wav = torch.from_numpy(data.T).mean(dim=0, keepdim=True)
    if rate != 16000:
        wav = torchaudio.functional.resample(wav, rate, 16000)
    with torch.no_grad():
        text = model(wav, language, "rnnt")
    if isinstance(text, (list, tuple)):
        text = text[0]
    duration = wav.shape[1] / 16000
    if response_format == "verbose_json":
        # No per-segment log-probabilities are exposed, so the backend
        # treats confidence as unknown and reads every value back.
        return {"text": text, "language": language, "duration": duration, "segments": []}
    return {"text": text}


if __name__ == "__main__":
    p = argparse.ArgumentParser()
    p.add_argument("--host", default="127.0.0.1")
    p.add_argument("--port", type=int, default=5057)
    a = p.parse_args()
    uvicorn.run(app, host=a.host, port=a.port)
