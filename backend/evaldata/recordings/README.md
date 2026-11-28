# Human recordings (held out)

This folder holds the frozen evaluation set of consented human recordings. The audio is never committed (see `.gitignore`); `manifest.json` and `recordings.lock` may be, because they carry only pseudonyms, consent record IDs and hashes.

Follow [docs/RECORDING_PROTOCOL.md](../../docs/RECORDING_PROTOCOL.md) to collect clips, then:

```sh
go run ./cmd/human-eval freeze -dir evaldata/recordings
go run ./cmd/human-eval run    -dir evaldata/recordings   # needs whisper.cpp on :8178
```

No human clips have been collected yet.
