# Recording protocol for the human evaluation set

This protocol is for the people who collect, store and review voice recordings for Pehli Saans. The recordings measure how well the voice pipeline understands real nurses in real rooms. They are a frozen held-out test set: nothing in them is used for training.

## What is recorded

Nurses (or nursing students) read short scripted commands from a reading sheet. They never speak about real patients. The sheet uses fictional bed numbers and readings, so a recording contains no health information about anyone.

Generate a sheet for each language:

```sh
go run ./cmd/human-eval prompts -locale hi-IN > sheet-hi.md   # also en-IN, mr-IN, bn-IN, ta-IN
```

## Consent

Before recording, give each speaker a consent form in a language they read fluently. It must say:

1. What is recorded: their voice reading the sheet, nothing else.
2. Why: to test whether the software understands spoken commands correctly.
3. Who can hear it: the project's evaluation team only. Clips are not published and not used to train any model.
4. How long it is kept: until the evaluation ends, at most 24 months, then deleted.
5. That taking part is voluntary, has no effect on their job or studies, and can be withdrawn at any time. Withdrawn clips are deleted and the set is re-frozen with the reason "consent withdrawn".

Record the signed form's ID (for example `form-12`), its date and its scope in the manifest. The scope must include `evaluation`. Store the forms themselves outside the repository.

## How to record

- **Rooms:** some clips in a quiet room, and most where the system will be used, with the room's normal sound: labour room, ward corridor, monitors and fans. Note the room (`labour_room`, `ward`, `quiet_room`) and noise level (`quiet`, `moderate`, `loud`).
- **Device:** the phone or headset the nurse would really use. Note it (for example `android-phone`).
- **Format:** WAV, mono, 16 kHz or higher. Leave about two seconds of silence before and after each line.
- **Takes:** one natural take per line. Do not coach pronunciation; mistakes are part of what is being measured.
- **Speakers:** aim for at least 10 speakers per language, with a mix of ages, regions and genders.

## De-identification

- **Speakers:** give each speaker a pseudonym such as `spk-07`. The manifest refuses anything else. Keep the key that links pseudonyms to people with the consent forms, not in the repository.
- **Free text:** the manifest has no free-text fields. It refuses unknown fields, so nobody can add a name, phone number or note by accident.
- **Off-script speech:** delete any clip in which someone says a name or other identifying detail, even by accident.

## Manifest

`evaldata/recordings/manifest.json`:

```json
{
  "schema": "pehli-saans-recordings",
  "version": 1,
  "clips": [
    {
      "id": "hi-spk07-fhr-140-1",
      "file": "hi/spk07/fhr-140-1.wav",
      "sha256": "<sha256 of the file>",
      "locale": "hi-IN",
      "case": "fhr-140",
      "speaker": "spk-07",
      "consent": { "recordId": "form-12", "scope": ["evaluation"], "date": "2026-12-03" },
      "environment": { "room": "labour_room", "noise": "moderate", "device": "android-phone" }
    }
  ]
}
```

`case` must name a line on that language's reading sheet. Compute hashes with `shasum -a 256 file.wav`.

## Freezing

Once a batch is complete, freeze it:

```sh
go run ./cmd/human-eval freeze -dir evaldata/recordings
```

This writes `recordings.lock` with the manifest's hash. Evaluation refuses to run if the manifest changes afterwards. Any later change, such as adding a batch or removing a withdrawn clip, needs an explicit re-freeze with a reason. The reason is kept in the lock's history:

```sh
go run ./cmd/human-eval freeze -dir evaldata/recordings -reason "added Marathi batch 2"
```

## Evaluating

```sh
go run ./cmd/human-eval run -dir evaldata/recordings
```

This writes `docs/HUMAN_EVAL.md` and `docs/HUMAN_EVAL.json`. Clips are scored by the same safety outcomes as the synthetic evaluation. The trainer (`make train`) reads `HUMAN_EVAL.json` and refuses to train on any text the recogniser heard from a human clip, so evaluation transcripts can never leak into the training corpus.
