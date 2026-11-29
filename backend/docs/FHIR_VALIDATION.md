# FHIR validation

The encounter exports in two forms:

- `GET /encounters/{id}/fhir`: a plain HL7 FHIR R4 document Bundle (the labour record).
- `GET /encounters/{id}/fhir?profile=abdm`: the same record profiled as an ABDM discharge summary. This is the form a referral or transfer takes through ABDM.

## What the ABDM export claims

Profiles are from the NRCeS FHIR Implementation Guide for ABDM, package `ndhm.in` 6.5.0. A profile is claimed (`meta.profile`) only on resources built to meet its published constraints.

| Resource | Profile | What makes it conform |
|---|---|---|
| Bundle | DocumentBundle | `meta.versionId`, `identifier` (system and value), `type: document`, `timestamp`, Composition first |
| Composition | DischargeSummaryRecord | `type` SNOMED CT 373942005 "Discharge summary"; labour, birth and postpartum readings in the PhysicalExamination section (SNOMED CT 425044008); oxytocin in an open "Medications administered" section (LOINC 29549-3, because the profile's Medications slice takes MedicationRequest and this is an administration); author and custodian are the facility |
| Patient (mother, newborn) | Patient | every identifier typed: the facility record as v2-0203 MR, the ABHA number and address with the NRCeS `ABHA` identifier-type code; a patient without one gets her record ID as MR, because the profile requires an identifier |
| Organization | Organization | `type` organization-type `prov`; the Health Facility Registry ID (`PEHLI_HFR_ID`, system `https://facility.ndhm.gov.in`) or, before registration, a local identifier typed `OIN` |
| Observation | Observation | claimed only on LOINC-coded readings (the profile's LOINC slice, with display). Contraction count and duration, uterine tone and skin-to-skin have no LOINC term and stay plain R4. |

Encounter, RelatedPerson, MedicationAdministration and Flag carry no profile claim; they are valid R4.

Mother and newborn are linked as the HL7 Longitudinal Maternal & Infant Health guide does: the mother's `Patient.link` points to a RelatedPerson (v3-RoleCode `NMTH`, natural mother) whose patient is the newborn, and the newborn's readings have the newborn as subject. That guide's own profiles build on US Core, so they are not claimed for an Indian facility.

## Running the validator

```sh
make validate-fhir    # needs Java 17+ and network access
```

`scripts/validate-fhir.sh`:

1. Downloads the official validator (`validator_cli.jar`, hapifhir/org.hl7.fhir.core).
2. Writes example bundles from the synthetic demo ward (`go run ./cmd/fhir-examples`).
3. Validates the plain bundles against R4, and the ABDM bundles with `-ig ndhm.in#6.5.0`.
4. Writes HTML reports to `.fhir-validation/`.

Codes are checked against tx.fhir.org. The bundles hold synthetic data only.

## Status

The profile mapping is built and unit-tested against the constraints above (`internal/fhir/abdm_test.go`). **The validator itself has not been run yet.** Running a downloaded jar needs explicit approval in the environment this was built in. Until it runs clean, the ABDM export is "built to the published constraints", not "validated". Record the result here when it does.
