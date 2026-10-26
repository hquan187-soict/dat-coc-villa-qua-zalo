/**
 * RAM Frame Wiper — Zero-Image compliance.
 * Wipes OffscreenCanvas pixel buffers and zeroes memory in finally blocks.
 * NEVER persist frame data to disk, IndexedDB, localStorage, or cloud.
 */

export interface DecodeResult<T> {
  data: T;
  wiped: boolean;
}

export async function withRAMWipe<T>(
  canvas: OffscreenCanvas,
  decodeFn: (ctx: OffscreenCanvasRenderingContext2D) => T
): Promise<DecodeResult<T>> {
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    throw new Error("Failed to get OffscreenCanvas 2D context");
  }

  let data: T;
  try {
    data = decodeFn(ctx);
  } finally {
    wipeCanvas(ctx, canvas.width, canvas.height);
  }

  return { data, wiped: true };
}

export function wipeCanvas(
  ctx: OffscreenCanvasRenderingContext2D,
  width: number,
  height: number
): void {
  ctx.clearRect(0, 0, width, height);

  const imageData = ctx.getImageData(0, 0, width, height);
  imageData.data.fill(0);
  ctx.putImageData(imageData, 0, 0);
}

export function wipePixelBuffer(buffer: Uint8Array | Uint8ClampedArray): void {
  buffer.fill(0);
}

export function wipeArrayBuffer(buffer: ArrayBuffer): void {
  new Uint8Array(buffer).fill(0);
}

export async function decodeFrameSafely<T>(
  imageData: ImageData,
  decodeFn: (pixels: Uint8ClampedArray, width: number, height: number) => T
): Promise<DecodeResult<T>> {
  let data: T;
  try {
    data = decodeFn(imageData.data, imageData.width, imageData.height);
  } finally {
    imageData.data.fill(0);
  }

  return { data, wiped: true };
}
