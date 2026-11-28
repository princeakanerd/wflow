#!/bin/sh
# Downloads the speech models into /models and verifies each against a pinned
# SHA-256. Files already present with the right hash are kept, so the
# service is cheap to re-run. Any mismatch fails the whole start-up.
set -eu
dest=${MODELS_DIR:-/models}
mkdir -p "$dest/piper"
hf=https://huggingface.co

fetch() { # url path sha256
  url=$1 path=$dest/$2 want=$3
  if [ -f "$path" ] && echo "$want  $path" | sha256sum -c -s 2>/dev/null; then
    echo "ok      $2"
    return
  fi
  echo "fetch   $2"
  curl -fL --retry 3 -o "$path.part" "$url"
  echo "$want  $path.part" | sha256sum -c -s || { echo "SHA-256 mismatch for $2" >&2; rm -f "$path.part"; exit 1; }
  mv "$path.part" "$path"
}

fetch $hf/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin \
  ggml-large-v3-turbo-q5_0.bin 394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2
fetch $hf/rhasspy/piper-voices/resolve/main/hi/hi_IN/pratham/medium/hi_IN-pratham-medium.onnx \
  piper/hi_IN-pratham-medium.onnx 169964b0871667f6793416d4b35e97357a68ba1ad01df8580c28048989ee7693
fetch $hf/rhasspy/piper-voices/resolve/main/hi/hi_IN/pratham/medium/hi_IN-pratham-medium.onnx.json \
  piper/hi_IN-pratham-medium.onnx.json b68edd2cd7950dd436314013b7cd12e9699e5a3f6fe5af5af94294cf6aa7b9fd
fetch $hf/rhasspy/piper-voices/resolve/main/en/en_US/lessac/medium/en_US-lessac-medium.onnx \
  piper/en_US-lessac-medium.onnx 5efe09e69902187827af646e1a6e9d269dee769f9877d17b16b1b46eeaaf019f
fetch $hf/rhasspy/piper-voices/resolve/main/en/en_US/lessac/medium/en_US-lessac-medium.onnx.json \
  piper/en_US-lessac-medium.onnx.json efe19c417bed055f2d69908248c6ba650fa135bc868b0e6abb3da181dab690a0
echo "models ready"
