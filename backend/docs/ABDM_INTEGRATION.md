# ABDM integration

The Ayushman Bharat Digital Mission (ABDM) lets a mother's records follow her across facilities with her consent. When a labour is referred from a CHC to a medical college, the receiving team should see her chart at once instead of a handwritten note. This document records what is built, what is not, and why.

## Built (v2.1)

| Piece | Where |
|---|---|
| ABHA linking: number (14 digits, shown as `12-3456-7890-1234`) and/or ABHA address (`name@abdm`, `name@sbx` in the sandbox), format-checked, marked `self-declared`, audited with only the last four digits | `POST /api/v1/encounters/{id}/abha`, `internal/abdm`, `internal/ward/abha.go` |
| FHIR R4 document Bundle of the encounter, the shape ABDM health-information types are built on: Composition, Patient with the ABHA under the ABDM identifier system `https://healthid.ndhm.gov.in`, Encounter, LOINC-coded observations, newborn linked to the mother, review alerts as Flags | `GET /api/v1/encounters/{id}/fhir`, `internal/fhir` |
| Referral packet: the referral summary and the FHIR record are marked ready by the Labour Sentinel when a review alert warrants it | `GET /api/v1/insights`, the web app's referral view |

Since v2.5, `GET /encounters/{id}/fhir?profile=abdm` profiles the bundle as an ABDM DischargeSummaryRecord (NRCeS ndhm.in 6.5.0): DocumentBundle, typed Patient identifiers including ABHA, the Health Facility Registry ID (`PEHLI_HFR_ID`), the readings in the PhysicalExamination section. The mapping and its status are in [FHIR_VALIDATION.md](FHIR_VALIDATION.md); it is built to the published constraints and awaits a clean run of the HL7 validator (`make validate-fhir`). The plain export keeps LOINC 15508-5 ("Labor and delivery records").

## Not built, and what it needs

Exchange through ABDM requires the facility to register as a Health Information Provider with the National Health Authority (sandbox first, then production), which issues gateway client credentials and requires public HTTPS callback endpoints. None of that can be done from this repository, so no gateway code is faked here.

| Milestone | What | Notes |
|---|---|---|
| M1 | ABHA creation and verification (Aadhaar or mobile OTP), so `verified` becomes true | Replace `self-declared` with the gateway's verification; keep the number masked in audit rows. |
| M2 | Care-context linking: discovery and linking of this encounter as a care context on the mother's ABHA, and the profiled FHIR bundle | Each encounter becomes a care context; the existing stable resource IDs make re-sharing idempotent. |
| M3 | Consent-based data flow as Health Information Provider: on a consent artefact from the consent manager, encrypt the bundle (ECDH key agreement as specified by ABDM) and push it to the requester's data-push URL | Runs as a background job like the follow-up outbox: queue in the ward transaction, push outside it, record the result. |

Sandbox credentials, the callback host and the encryption keys would be new configuration (`PEHLI_ABDM_*`), validated at start-up like the WhatsApp settings.

## Why the identifier system

NRCeS FHIR examples for ABDM carry the ABHA number as `Patient.identifier` with system `https://healthid.ndhm.gov.in`. The ABHA address has no separate system in those examples, so it is exported with only a type text ("ABHA address") rather than an invented URI.
