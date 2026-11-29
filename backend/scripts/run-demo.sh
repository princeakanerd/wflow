#!/bin/sh
# One command for the full local demo: Whisper hears (every language), the
# Indian Piper and macOS voices speak, and the app is served at
# http://127.0.0.1:8787. Engines that are not installed are skipped; the
# app then falls back to the browser's recogniser and voices.
set -eu
# The engines run at lower priority (nice) so the screen and the browser
# always win the CPU; the assistant's model is sized for one short
# conversation at a time. ASSISTANT=0 leaves it out (it takes 7.7 GB).
low="nice -n 10"
here=$(cd "$(dirname "$0")/.." && pwd)
cd "$here"
pids=""
cleanup() { [ -n "$pids" ] && kill $pids 2>/dev/null; }
trap cleanup EXIT INT TERM

wait_port() { # name port
  i=0
  until curl -s -o /dev/null "http://127.0.0.1:$2/" 2>/dev/null; do
    i=$((i + 1)); [ $i -gt 120 ] && { echo "$1 did not start"; return 1; }; sleep 0.5
  done
  echo "$1 ready on :$2"
}

model=models/ggml-large-v3-turbo-q5_0.bin
if command -v whisper-server >/dev/null && [ -f "$model" ]; then
  $low whisper-server -m "$model" --port 8178 --convert -l auto -t 4 >/tmp/pehli-whisper.log 2>&1 &
  pids="$pids $!"
  wait_port Whisper 8178 && export PEHLI_WHISPER_URL=http://127.0.0.1:8178
else
  echo "Whisper not found (brew install whisper-cpp; model in $model): the browser recogniser is used."
fi

piper=${PIPER_PYTHON:-$HOME/.local/share/uv/tools/piper-tts/bin/python}
first=$(ls models/piper/*-medium.onnx 2>/dev/null | head -1 || true)
if [ -x "$piper" ] && [ -n "$first" ]; then
  $low "$piper" -m piper.http_server -m "$first" --data-dir models/piper --port 5055 >/tmp/pehli-piper.log 2>&1 &
  pids="$pids $!"
  wait_port Piper 5055 && export PEHLI_PIPER_URL=http://127.0.0.1:5055
else
  echo "Piper not found (uv tool install piper-tts; make voices): macOS and eSpeak voices are used."
fi

# The follow-up assistant: a local Gemma 3 12B through llama.cpp, started
# only when the model file is present (about 7 GB, once):
# curl -L -C - -o ~/models/gemma-3-12b-it-Q4_K_M.gguf \
#   https://huggingface.co/ggml-org/gemma-3-12b-it-GGUF/resolve/main/gemma-3-12b-it-Q4_K_M.gguf
gguf=${PEHLI_LLM_GGUF:-$HOME/models/gemma-3-12b-it-Q4_K_M.gguf}
if [ "${ASSISTANT:-1}" != 0 ] && command -v llama-server >/dev/null && [ -s "$gguf" ]; then
  # -c 4096 -np 1: one conversation of a few hundred tokens. The default
  # (4 slots of 85k tokens) reserved 2.4 GB more and kept a core busy.
  $low llama-server -m "$gguf" --port 8081 --jinja -ngl 99 -c 4096 -np 1 >/tmp/pehli-llm.log 2>&1 &
  pids="$pids $!"
  i=0; until curl -s http://127.0.0.1:8081/health | grep -q ok; do i=$((i+1)); [ $i -gt 240 ] && break; sleep 0.5; done
  export PEHLI_LLM_URL=http://127.0.0.1:8081/v1/chat/completions PEHLI_LLM_MODEL=gemma-3-12b
  echo "Follow-up assistant ready on :8081"
fi

# Punjabi, Assamese and Odia (Meta MMS, CC-BY-NC: demonstrations only):
# native-speaker voices, and a recogniser for them (Whisper has no Odia).
# On by default for the demo; DEMO_MMS=0 leaves them out. The first start
# downloads about 4 GB.
if [ "${DEMO_MMS:-1}" = 1 ] && command -v uv >/dev/null; then
  $low uv run --python 3.12 --with torch --with transformers --with scipy tools/mms-tts/server.py --port 5056 >/tmp/pehli-mms.log 2>&1 &
  pids="$pids $!"
  $low uv run --python 3.12 --with torch --with torchaudio --with transformers --with fastapi --with uvicorn \
    --with python-multipart --with soundfile tools/mms-asr/server.py --port 5058 >/tmp/pehli-mms-asr.log 2>&1 &
  pids="$pids $!"
  wait_port "MMS voices" 5056 && export PEHLI_MMS_TTS_URL=http://127.0.0.1:5056
  i=0; until curl -s http://127.0.0.1:5058/health | grep -q '"ok"'; do i=$((i+1)); [ $i -gt 600 ] && break; sleep 1; done
  curl -s http://127.0.0.1:5058/health | grep -q '"ok"' && export PEHLI_MMS_ASR_URL=http://127.0.0.1:5058/v1 && echo "MMS recogniser ready on :5058"
fi

[ -d ../frontend/dist ] || (cd ../frontend && npm run build)
export PEHLI_WEB_DIR=../frontend/dist
echo "Open http://127.0.0.1:8787"
go build -o bin/pehli-saans ./cmd/pehli-saans
./bin/pehli-saans
