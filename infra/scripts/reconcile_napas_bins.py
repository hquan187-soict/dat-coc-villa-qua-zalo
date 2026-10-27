# Reconciles backend/internal/truststay/bank_names_vietqr.go against the NAPAS VietQR member list.
# Fetch the member list first (public, no auth), then run this script:
#
#   curl -s https://api.vietqr.io/v2/banks -o napas_banks.json
#   python3 -I infra/scripts/reconcile_napas_bins.py napas_banks.json
#
# Existing entries are kept VERBATIM (friendly display names the tests rely on); only BINs absent
# from the Go file are added, using the member list's name/shortName. Nothing is edited by hand.
import json, os, re, sys

HERE = os.path.dirname(os.path.abspath(__file__))
GO = os.path.join(HERE, "..", "..", "backend", "internal", "truststay", "bank_names_vietqr.go")
NAPAS = sys.argv[1]

src = open(GO, encoding="utf-8").read()
kept = {}
for m in re.finditer(r'"(\d{6})":\s*\{Short:\s*"((?:[^"\\]|\\.)*)",\s*Full:\s*"((?:[^"\\]|\\.)*)"\}', src):
    kept[m.group(1)] = (m.group(2), m.group(3))  # already escaped as written


def esc(s):
    return s.replace("\\", "\\\\").replace('"', '\\"').strip()


data = json.load(open(NAPAS, encoding="utf-8"))["data"]
merged = dict(kept)
added = 0
for b in data:
    bin_ = b.get("bin")
    if not bin_ or bin_ in merged:
        continue
    merged[bin_] = (esc(b.get("shortName", "") or bin_), esc(b.get("name", "")))
    added += 1

header = (
    "// Code generated: start from vietnam-qr-pay@1.5.1 snapshot (friendly display names) and union\n"
    "// with the NAPAS VietQR member list from api.vietqr.io/v2/banks (reconciled 2026-11-06, W9).\n"
    "// Existing names are kept verbatim; only BINs absent upstream were added. DO NOT EDIT by hand:\n"
    '// re-run infra/scripts/reconcile_napas_bins.py. BINs listed twice upstream keep both names "A / B".\n'
    "\npackage truststay\n\n"
    "// BankName is how the public page names a VietQR acquirer BIN.\n"
    "type BankName struct {\n\tShort string\n\tFull  string\n}\n\n"
    "var vietQRBanks = map[string]BankName{\n"
)
lines = [f'\t"{b}": {{Short: "{merged[b][0]}", Full: "{merged[b][1]}"}},' for b in sorted(merged)]
open(GO, "w", encoding="utf-8").write(header + "\n".join(lines) + "\n}\n")
print(f"added={added} total={len(merged)}")
