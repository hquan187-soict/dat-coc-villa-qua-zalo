---
name: cccd-asm-compliance-check
description: >
  Audits CCCD/Can Cuoc QR decoding logic and ASM Ministry of Public Security
  15-column Excel export for legal compliance with Decree 356/2025/ND-CP,
  Decree 330/2026/ND-CP, and Circular 16/2024/TT-BCA.
---
# CCCD & ASM Compliance Check Skill

## Scope
- `frontend/src/features/zero-image-checkin/cccd_qr_decoder.ts`
- `frontend/src/features/zero-image-checkin/ram_frame_wiper.ts`
- `backend/internal/asmexport/asm_15col_excel_builder.go`

## Audit Steps

### 1. QR Decoder Compliance
- [ ] Supports pre-07/2024 Chip CCCD (front QR, 7 pipe `|` delimited fields).
- [ ] Supports post-07/2024 Can Cuoc (Circular 16/2024/TT-BCA back QR, 7+ fields).
- [ ] Split by `|` does NOT use `.filter(Boolean)` — empty index `[1]` preserved.
- [ ] 12-digit ID cross-validation: province code `[0..2]` in `001-096`, gender/century `[3]` in `0,1,2,3`, birth year `[4..5]` matches.

### 2. RAM Wipe (Zero-Image)
- [ ] `pixelBuffer.fill(0)` called inside `finally` block.
- [ ] `OffscreenCanvas` cleared inside `finally` block.
- [ ] No `toDataURL()`, `toBlob()`, or storage API used to persist frame data.
- [ ] No base64 image strings logged or transmitted.

### 3. ASM 15-Column Excel Export
- [ ] Exactly 15 columns in correct order per Ministry of Public Security format.
- [ ] Column 7 (`idNumber`) forced to String type to preserve leading zeros.
- [ ] Export deadline logic: generated before 23:00 daily.
- [ ] File uses `.xlsx` format (not `.xls` or `.csv`).
- [ ] No raw citizen ID numbers in log output.

## Output
Report findings as `[PASS/FAIL] check — detail`.
End with `//Next: <recommended action>`.
