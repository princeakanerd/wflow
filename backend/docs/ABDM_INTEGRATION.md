# ABDM integration

The Ayushman Bharat Digital Mission (ABDM) lets a mother's records follow her across facilities with her consent. When a labour is referred from a CHC to a medical college, the receiving team should see her chart at once instead of a handwritten note. This document records what is built, what is not, and why.

## Built (v2.1)

| Piece | Where |
|---|---|
| ABHA linking: number (14 digits, shown as `12-3456-7890-1234`) and/or ABHA address (`name@abdm`, `name@sbx` in the sandbox), format-checked, marked `self-declared`, audited with only the last four digits | `POST /api/v1/encounters/{id}/abha`, `internal/abdm`, `internal/ward/abha.go` |
| FHIR R4 document Bundle of the encounter, the shape ABDM health-information types are built on: Composition, Patient with the ABHA under the ABDM identifier system `https://healthid.ndhm.gov.in`, Encounter, LOINC-coded observations, newborn linked to the mother, review alerts as Flags | `GET /api/v1/encounters/{id}/fhir`, `internal/fhir` |
| Referral packet: the referral summary and the FHIR record are marked ready by the Labour Sentinel when a review alert warrants it | `GET /api/v1/insights`, the web app's referral view |

Since v2.5, `GET /encounters/{id}/fhir?profile=abdm` profiles the bundle as an ABDM DischargeSummaryRecord (NRCeS ndhm.in 6.5.0): DocumentBundle, typed Patient identifiers including ABHA, the Health Facility Registry ID (`PEHLI_HFR_ID`), the readings in the PhysicalExamination section. The mapping and its status are in [FHIR_VALIDATION.md](FHIR_VALIDATION.md); it is built to the published constraints and awaits a clean run of the HL7 validator (`make validate-fhir`). The plain export keeps LOINC 15508-5 ("Labor and delivery records").

## Built (v2.6): the HIP exchange

Against the documented HIE-CM v3 contract, tested with a fake gateway and a fake HIU (`internal/httpapi/abdm_test.go`); live use needs the facility's NHA registration and sandbox credentials.

| Piece | Where |
|---|---|
| Gateway session (`/gateway/v3/sessions`, cached), REQUEST-ID, TIMESTAMP, X-CM-ID and X-HIP-ID on every call | `internal/abdm/gateway.go` |
| Callbacks verified: RS256 bearer token signed by a key from the gateway's key set (`PEHLI_ABDM_JWKS_URL`), not expired; unsigned, forged or expired tokens get 401 | `Gateway.VerifyCallback` |
| HIP-initiated linking: `POST /encounters/{id}/abdm/link` queues it; the sweeper asks for a link token (`/v3/token/generate-token`), the token arrives on `/api/v3/hip/token/on-generate-token`, then the encounter is linked as care context `LD-<id>` (`/hip/v3/link/carecontext`, X-LINK-TOKEN), confirmed on `/api/v3/link/on_carecontext`. The link token is stored with the ward, never shown or audited | `internal/ward/abdm_hip.go`, `internal/service/abdm.go` |
| Consent notifications on `/api/v3/consent/request/hip/notify`: recorded (care contexts, HI types, date range, erase date) and acknowledged with the callback's request ID; a consent for another facility is refused; revoking stops queued requests | |
| Health-information requests on `/api/v3/hip/health-information/request`: honoured only for a consent granted to this HIP, within its date range and erase date, with unexpired key material. Each consented care context's ABDM-profiled record (DischargeSummaryRecord) is encrypted with fresh Fidelius key material, pushed to the requester's https `dataPushUrl` with an MD5 checksum of the content, and reported with `/data-flow/v3/health-information/notify`. Refused requests are answered ERRORED and nothing is pushed. A redelivered request does not push twice | |
| Fidelius: ECDH on BouncyCastle's Weierstrass Curve25519, HKDF-SHA256, AES-256-GCM; reproduces the Fidelius CLI's published key pairs, X.509 encoding and ciphertext byte for byte | `internal/abdm/fidelius.go` |

Every call is made by the sweeper from work recorded in the ward transaction, so a callback is answered with 202 at once and a crash loses nothing. Configuration: `PEHLI_ABDM_CLIENT_ID`, `_CLIENT_SECRET`, `_GATEWAY` (sandbox by default), `_CM_ID` (`sbx`), `_JWKS_URL`, and `PEHLI_HFR_ID` as the HIP ID. The bridge URL registered with ABDM is this server's public base.

## Not built, and what it needs

Exchange through ABDM requires the facility to register as a Health Information Provider with the National Health Authority (sandbox first, then production), which issues gateway client credentials and requires public HTTPS callback endpoints. None of that can be done from this repository, so no gateway code is faked here.

| Milestone | What | Notes |
|---|---|---|
| M1 | ABHA creation and verification (Aadhaar or mobile OTP), so `verified` becomes true | Replace `self-declared` with the gateway's verification; keep the number masked in audit rows. |
| M2 | HIP-initiated linking, consent and encrypted data push | **Built v2.6** (above). Patient-initiated discovery (a mother searching her PHR app for this facility's records) is not built. |
| M3 | Acting as a Health Information User: request consent for the mother's antenatal records, receive and decrypt them (Fidelius decryption exists) | Not built. |

Sandbox credentials, the callback host and the encryption keys would be new configuration (`PEHLI_ABDM_*`), validated at start-up like the WhatsApp settings.

## Why the identifier system

NRCeS FHIR examples for ABDM carry the ABHA number as `Patient.identifier` with system `https://healthid.ndhm.gov.in`. The ABHA address has no separate system in those examples, so it is exported with only a type text ("ABHA address") rather than an invented URI.
