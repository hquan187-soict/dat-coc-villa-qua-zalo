---
trigger: model_decision
description: >
  Triggered when the model decides to process CCCD/Can Cuoc images or QR data.
  Enforces Zero-Image compliance: all pixel buffers must be wiped in RAM,
  no citizen ID images written to disk or cloud storage.
globs:
  - "frontend/wasm/**/*"
  - "frontend/src/features/zero-image-checkin/**/*"
---
# WASM RAM Security — Zero-Image Compliance

## Invariants
1. **No disk writes**: CCCD/Can Cuoc frame data MUST NOT be written to filesystem, IndexedDB, localStorage, or any cloud storage.
2. **RAM-only decode**: QR/MRZ decoding happens exclusively in WASM linear memory or `OffscreenCanvas`.
3. **Mandatory wipe**: `pixelBuffer.fill(0)` and `canvas.getContext('2d').clearRect(0, 0, w, h)` MUST execute inside a `finally` block after every decode operation.
4. **No image logging**: Never log, transmit, or cache raw pixel data, base64 image strings, or decoded frame snapshots.
5. **WASM memory**: If using Rust/Go WASM, zero the allocated memory slice before returning to JS host.

## Validation
- Grep for any `toDataURL`, `toBlob`, `createImageBitmap` persisting to storage -> CRITICAL violation.
- Grep for `localStorage.setItem` or `indexedDB` near image/frame variables -> CRITICAL violation.
- Verify every `OffscreenCanvas` usage has a paired `fill(0)` in `finally`.
