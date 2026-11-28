# Research: problems Pehli Saans can address

This note collects evidence on the problems around labour-room care in India that a voice-first, multilingual system can reduce. Each problem lists its source and the requirement IDs it led to (section 13 of [FUNCTIONAL_REQUIREMENTS.md](FUNCTIONAL_REQUIREMENTS.md)). Sources were read in November 2026.

## 1. Labour monitoring is under-documented

- **Partograph use is low.** In high-caseload public facilities in India, partograph use was 29% at baseline and reached 61% only after a dedicated quality-improvement project. That means many labours are not charted, or are charted after the fact. ([Strengthening the use of partograph in high caseload public health facilities in India](https://www.academia.edu/81347578/Strengthening_the_use_of_partograph_in_high_caseload_public_health_facilities_in_India_through_an_integrated_quality_improvement_approach))
- **LaQshya has measurement gaps.** India's labour-room quality programme covers 76% of WHO's 352 maternal and newborn quality measures, but it does not assess some crucial elements. ([Singh et al. 2024, PMC10993574](https://pmc.ncbi.nlm.nih.gov/articles/PMC10993574/))
- **Documentation costs nurses a large share of the shift.** Acute-care nurses spend 19–35% of a 12-hour shift documenting in flowsheets. Speech recognition saved 9–9.7% of shift-assessment documentation time, and 2.3–6.1 minutes per scenario compared with keyboard charting. ([HIMSS](https://www.himss.org/resources/speech-recognition-technology-increasing-nursing-documentation-efficiency/); [Mayer 2021, PubMed 34347642](https://pubmed.ncbi.nlm.nih.gov/34347642/))

Already addressed by v0.1–v1.6. Extended by free-text dictation (BFR-DIC) and postpartum and newborn charting (BFR-PPC).

## 2. Language discordance harms care

A 2026 study in Bengaluru covered 25 patients and 25 health workers who between them spoke 11 languages. ([Kozan, Siddaiah & Dasgupta 2026, Frontiers in Communication](https://www.frontiersin.org/journals/communication/articles/10.3389/fcomm.2026.1848819/full))

- **Diagnosis:** 48% of patients believed they were misdiagnosed or not diagnosed because of language. 24% of health workers admitted misdiagnosing or failing to diagnose in language-discordant encounters.
- **Quality of care:** 72% of patients said their care was compromised.
- **Health information:** 76% lack health information in their own language. 20% struggle with written materials such as vaccination cards, prescriptions and discharge instructions.
- **Interpreters:** 88% of patients and 68% of health workers rely on informal interpreters, including relatives, other patients and security guards.
- **Translation apps:** only 28% of health workers use them, and they report that the output "often lacked sense" for medical talk.
- **Consent:** providers reported difficulty explaining consent, medication and health education.

Wider evidence points the same way. A systematic review links language barriers to errors and to patients who avoid or abandon conversations with nurses ([PMC7201401](https://pmc.ncbi.nlm.nih.gov/articles/PMC7201401/)). A scoping review found that managing language at admission and discharge reduces length of stay, errors and readmissions ([PMC8011998](https://pmc.ncbi.nlm.nih.gov/articles/PMC8011998/)).

India's language spread makes this structural rather than occasional. Only 43.6% of people declare Hindi as their mother tongue; Bengali is 8.3%, Marathi 6.9% and Telugu 6.7%, with Tamil, Gujarati, Urdu, Kannada, Odia, Malayalam, Punjabi and Assamese following ([Census 2011](https://bharatatglance.com/data-of-bharat-detail/languages-by-number-of-speakers-2011-census)). Nurses also migrate between states: a Kerala nurse in a Delhi labour room, or a Bengali-speaking mother in Bengaluru.

Led to BFR-LNG-07 to BFR-LNG-14 (every major language, language identification, native read-backs), BFR-INT (a vetted interpreter phrasebook) and BFR-PAT (counselling in the mother's language).

## 3. Blind and low-vision users are poorly served

- **Law.** The RPwD Act 2016 obliges service providers to make ICT accessible, with GIGW 3.0 and IS 17802 as the technical standards. ([EqualWeb summary](https://www.equalweb.com/platform/standards/india.html); [ICMR](https://www.icmr.gov.in/icmrobject/uploads/Documents/1744345363_disabilityaccessibilityicmr-07-02-2025.pdf))
- **Phone screen readers.** Built-in screen readers "sound robotic in Hindi and are close to unusable in Tamil, Telugu, or Bengali" ([Sarvam accessibility](https://www.sarvam.ai/text-to-speech/accessibility)). A visual dashboard read by a generic screen reader is therefore not enough. The system itself must narrate, in the user's language, and charts need spoken descriptions.
- **Emergency-care guidance.** Guidance for blind patients recommends screen-reader-compatible discharge information and verbal confirmation of instructions. ([PMC11112656](https://pmc.ncbi.nlm.nih.gov/articles/PMC11112656/))

Led to BFR-ACC: page narration in every language, voice navigation, spoken chart descriptions, earcons, speech-rate control and audio-only confirmation.

## 4. Mothers leave without understanding danger signs

- **Danger signs.** Knowledge of maternal and newborn danger signs is low in rural India, and audio or community education measurably improves it. ([Ahmad 2021, PMC7824939](https://pmc.ncbi.nlm.nih.gov/articles/PMC7824939/); [Wardha study](https://www.researchgate.net/publication/24356423_A_community_based_approach_to_improve_health_care_seeking_for_newborn_danger_signs_in_rural_Wardha_India))
- **Audio messages work at scale.** MoHFW's Kilkari service sends weekly recorded maternal and child-health messages by phone and has reached millions of women. ([GSMA](https://www.gsma.com/mobilefordevelopment/resources/kilkari-a-maternal-and-child-health-service-in-india-lessons-learned-and-best-practices-for-deployment-at-scale/))
- **Early breastfeeding.** Initiation within one hour of birth was 41.8% in NFHS-5 (2019–21). ([MoHFW reply to Parliament](https://sansad.in/getFile/annex/271/AU1090_TDOtMF.pdf?source=pqars); [Sharma 2023, PMC10245522](https://pmc.ncbi.nlm.nih.gov/articles/PMC10245522/))

Led to BFR-PAT (spoken counselling and discharge scripts in the mother's language) and BFR-PPC-05 (a timer and reminder for breastfeeding within one hour).

## 5. Postpartum haemorrhage is detected late

- **Measuring blood loss.** WHO's 2023 recommendations call for objective measurement of postpartum blood loss with a calibrated drape, and a first-response treatment bundle (E-MOTIVE) triggered early. ([WHO evidence annex](https://www.ncbi.nlm.nih.gov/books/NBK598973/table/webannexa.tab1/?report=objectonly); [E-MOTIVE trial](https://trialscreen.org/trials/post-partum-haemorrhage-clinical-to-effectiveness-care-bundle-prevent-bleeding-trial-nct04341662))
- **Nurses' skills.** Nurses' skills in preventing postpartum haemorrhage were found inadequate. ([IJHS](https://sciencescholar.us/journal/index.php/ijhs/article/view/11288))

Led to BFR-PPC (postpartum monitoring by voice: blood loss, uterine tone and vitals, with WHO trigger alerts).

## 6. Referral communication fails

- **Three delays.** Maternal deaths are analysed with the "three delays" model: seeking, reaching and receiving care. One series attributes 61.5% of third-delay deaths to complications during treatment, and studies describe a culture of downstream blaming between facilities. ([Mohan 2022, PMC9883712](https://pmc.ncbi.nlm.nih.gov/articles/PMC9883712/); [Three delay model 2026](https://www.gynaecologyjournal.com/archives/2026/vol10issue4/D/10-4-34))
- **What the receiving team needs.** A referral summary with readings, times and actions, available immediately, written for the receiving team and also explained to the family in their language.

Led to BFR-REF (a referral summary generated from the chart, in English and the family's language).

## 7. Existing tools

| Tool | What it does | Gap Pehli Saans fills |
|---|---|---|
| Janitri (labour monitors and partograph app) | Monitoring devices and a digital partograph | Hands-free voice entry with sterile gloves, and multilingual read-back |
| Safe Delivery App (Maternity Foundation) | Clinical guidance and training for birth attendants ([PubMed 35977730](https://pubmed.ncbi.nlm.nih.gov/35977730/)) | Charting, alerts and handover |
| Kilkari and Mobile Academy (MoHFW, ARMMAN) | Recorded audio messages for mothers and ASHAs | Bedside, situation-specific counselling |
| Generic translation apps | Free translation | Untrusted for medical speech; Pehli Saans uses vetted phrases and labels anything machine-translated |
| Phone screen readers | Read the screen aloud | Unusable in many Indian languages; Pehli Saans narrates natively |

## 8. Open models that make "no language barrier" possible

All of these are free, and their licences were checked on the Hugging Face model records.

| Purpose | Model | Languages | Licence | Notes |
|---|---|---|---|---|
| Speech recognition | AI4Bharat IndicConformer-600M-multilingual | All 22 scheduled languages | MIT | ONNX weights, so it runs on CPU without NeMo; gated (needs a Hugging Face login) |
| Speech synthesis | AI4Bharat Indic Parler-TTS | 18+ including as, bn, gu, hi, kn, ml, mr, or, pa, ta, te, ur | Apache-2.0 | 0.9 B parameters; gated |
| Translation | AI4Bharat IndicTrans2 distilled (en↔indic, 200 M) | 22 scheduled languages | MIT | Gated |
| Speech recognition (in use) | whisper.cpp large-v3-turbo | Many, including hi, bn, mr, ta, te, gu, kn, ml, pa, ur, as | MIT | Weak on Indic numbers (v1.3 gate) |
| Speech synthesis (fallback) | eSpeak NG | Nearly every Indian language | GPL-3.0 (separate process) | Robotic but offline and universal |
| Number words | Unicode CLDR spell-out rules | hi, bn, mr, te, ta, gu, ur, kn, or, ml, pa, en (not as) | Unicode-3.0 | Vendored |

These sources shape the plan in section 13 of the requirements.
