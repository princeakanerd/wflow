VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION:v%=%)

.PHONY: demo voices all build test race vet fmt lint cover run clean validate-fhir train eval-speech eval-languages eval-human openapi soak train-langid web run-web

all: lint test build

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o bin/pehli-saans ./cmd/pehli-saans

test:
	go test -count=1 ./...

race:
	go test -race -count=1 ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

# lint fails when any file is not gofmt-formatted or vet reports a problem.
lint: vet
	@test -z "$$(gofmt -l cmd internal)" || (gofmt -l cmd internal; echo "run 'make fmt'"; exit 1)

cover:
	mkdir -p bin
	go test -count=1 -coverpkg=./... -coverprofile=bin/cover.out ./... && go tool cover -func=bin/cover.out | tail -1

run:
	go run ./cmd/pehli-saans

# web builds the product site and ward app (frontend/) once.
web:
	cd ../frontend && npm ci && npm run build

# run-web serves the built web app from the API at http://127.0.0.1:8787.
run-web:
	PEHLI_WEB_DIR=../frontend/dist go run ./cmd/pehli-saans

# train regenerates the synthetic corpus, retrains the utterance classifier
# deterministically, and rewrites internal/nlu/model and docs/INTENT_MODEL.md.
train:
	go run ./cmd/train-intent

# train-langid retrains the same-script language identifier (internal/langid)
# deterministically in about a second and rewrites docs/LANGID_MODEL.md.
train-langid:
	go run ./cmd/train-langid

# eval-speech needs running Piper (:5055) and whisper.cpp (:8178) servers; see
# README "Free voice models". It rewrites docs/SPEECH_EVAL.md and .json.
eval-speech:
	go run ./cmd/speech-eval

# eval-languages is the release gate for Marathi, Bengali and Tamil. It needs
# whisper.cpp (:8178), eSpeak NG and the evaluation-only MMS-TTS server
# (tools/mms-tts, :5056). It rewrites docs/SPEECH_EVAL_LANGUAGES.md and .json.
eval-languages:
	go run ./cmd/lang-eval

# eval-human scores the frozen human-recording set (docs/RECORDING_PROTOCOL.md).
eval-human:
	go run ./cmd/human-eval run -dir evaldata/recordings

# soak runs the one-hour reliability soak and writes docs/SOAK.md; override
# with SOAK_DURATION=10m.
SOAK_DURATION ?= 1h
soak:
	go run ./cmd/soak -duration $(SOAK_DURATION)

# openapi regenerates docs/openapi.json from the route table; the httpapi
# tests fail when the committed file is stale.
openapi:
	go run ./cmd/openapi

clean:
	go clean ./...
	rm -f bin/pehli-saans bin/cover.out

# validate-fhir checks the example bundles with the official HL7 validator,
# plain R4 and ABDM-profiled (docs/FHIR_VALIDATION.md). Needs Java 17+.
validate-fhir:
	./scripts/validate-fhir.sh

# voices downloads the Indian Piper voices into models/piper (about 600 MB).
voices:
	./scripts/download-voices.sh

# demo runs the full local stack: Whisper, the Indian voices and the web app.
demo:
	./scripts/run-demo.sh
