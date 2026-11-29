#!/bin/sh
# Downloads the Indian Piper voices (rhasspy/piper-voices, Hugging Face) the
# backend uses by default (internal/speech/piper DefaultVoices) into
# models/piper. Each is about 60 MB; existing files are kept.
set -eu
dir=${1:-$(cd "$(dirname "$0")/.." && pwd)/models/piper}
mkdir -p "$dir"
base=https://huggingface.co/rhasspy/piper-voices/resolve/main
for v in hi_IN-priyamvada-medium mr_IN-google-medium gu_IN-google-medium ml_IN-meera-medium ne_NP-google-medium \
  ur_PK-aegis_female-medium te_IN-padmavathi-medium ta_IN-google-medium kn_IN-google-medium bn_BD-google-medium; do
  locale=${v%%-*}; lang=${locale%%_*}; rest=${v#*-}; name=${rest%-*}; quality=${rest##*-}
  for ext in onnx onnx.json; do
    f="$dir/$v.$ext"
    [ -s "$f" ] && continue
    curl -fsSL -o "$f.part" "$base/$lang/$locale/$name/$quality/$v.$ext" && mv "$f.part" "$f"
  done
  echo "$v"
done
