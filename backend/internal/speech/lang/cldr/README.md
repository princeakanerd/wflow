# CLDR spell-out rules

`bn.xml`, `gu.xml`, `hi.xml`, `kn.xml`, `ml.xml`, `mr.xml`, `or.xml`, `pa.xml`, `ta.xml`, `te.xml` and `ur.xml` are copied unchanged from the Unicode CLDR repository (`common/rbnf/`, main branch, fetched 2026-11-28); `ne.xml` likewise on 2026-11-29. CLDR has no Assamese or Sindhi rules, so those two read digits only. They are © Unicode, Inc. and distributed under the Unicode License v3 (SPDX `Unicode-3.0`; the files' own header names `Unicode-DFS-2016`).

The `lang` package evaluates their `%spellout-numbering` and `%spellout-cardinal` rule sets for 0–999 to build each language's number vocabulary, so no number word is typed by hand. `hi.xml` is used only by a test that checks the evaluator against the hand-written Hindi lexicon.
