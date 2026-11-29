#!/bin/sh
# Validates the example bundles with the official HL7 FHIR validator
# (docs/FHIR_VALIDATION.md): the plain export against base FHIR R4, and the
# ABDM export against the NRCeS implementation guide (ndhm.in 6.5.0).
# Needs Java 17+ and network access (the validator, the IG package, and the
# tx.fhir.org terminology server for LOINC and SNOMED CT codes; the bundles
# hold synthetic demo data only).
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
work=${FHIR_WORK:-$here/.fhir-validation}
java=${JAVA:-java}
mkdir -p "$work"
jar="$work/validator_cli.jar"
if [ ! -f "$jar" ]; then
  curl -fsSL -o "$jar" https://github.com/hapifhir/org.hl7.fhir.core/releases/latest/download/validator_cli.jar
fi
(cd "$here" && go run ./cmd/fhir-examples -out "$work/examples" >/dev/null)
ex="$work/examples"
echo "== Plain FHIR R4"
"$java" -jar "$jar" "$ex/birth.json" "$ex/labour.json" -version 4.0.1 -html-output "$work/plain.html" | tee "$work/plain.txt" | grep -E "^(Success|\*FAILURE\*|  (Error|Warning))" || true
echo "== ABDM (NRCeS ndhm.in 6.5.0)"
"$java" -jar "$jar" "$ex/birth.abdm.json" "$ex/labour.abdm.json" -version 4.0.1 -ig ndhm.in#6.5.0 -html-output "$work/abdm.html" | tee "$work/abdm.txt" | grep -E "^(Success|\*FAILURE\*|  (Error|Warning))" || true
if grep -q "FAILURE" "$work/plain.txt" "$work/abdm.txt"; then
  echo "validation found errors: see $work/plain.html and $work/abdm.html"
  exit 1
fi
echo "no errors"
