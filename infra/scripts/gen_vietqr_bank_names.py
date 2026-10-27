# Regenerates backend/internal/truststay/bank_names_vietqr.go from vietnam-qr-pay dist/constants/banks.js
# (download the npm tarball, check its sha512 against `npm view vietnam-qr-pay@<v> dist.integrity`,
# extract, then run: python3 -I gen_vietqr_bank_names.py package/dist/constants/banks.js > ...).
# Parses the file as text with a regex; never executes the package JavaScript.
import json, re, sys
src = open(sys.argv[1], encoding="utf-8").read()
banks = {}
for m in re.finditer(r"\{\s*key:[^{}]*?name:\s*'([^']*)',\s*bin:\s*'(\d{6})',\s*shortName:\s*'([^']*)'", src, re.S):
    name, b, short = m.groups()
    if b in banks:
        banks[b]["short"] += " / " + short
        banks[b]["name"] += " / " + name
    else:
        banks[b] = {"short": short, "name": name}
def q(s):
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"') + '"'
lines = [
    "// Code generated from vietnam-qr-pay@1.5.1 dist/constants/banks.js (npm, MIT,",
    "// integrity sha512-ECA1DQKFBeOeUX3naRBHJXKOpD+TJ0kOqQsOMGBPd1KqBHdRBnvT6A8sTdRroqDj16tYGj2I4W0GAMxPDe8DBQ==),",
    "// snapshot 2026-10-27 (Z8). DO NOT EDIT by hand: regenerate, then cross-check against the",
    "// NAPAS member list (U6). BINs listed twice upstream (renamed banks) keep both names \"A / B\".",
    "",
    "package truststay",
    "",
    "// BankName is how the public page names a VietQR acquirer BIN.",
    "type BankName struct {",
    "\tShort string",
    "\tFull  string",
    "}",
    "",
    "var vietQRBanks = map[string]BankName{",
]
for b in sorted(banks):
    lines.append(f"\t{q(b)}: {{Short: {q(banks[b]['short'])}, Full: {q(banks[b]['name'])}}},")
lines.append("}")
print("\n".join(lines))
