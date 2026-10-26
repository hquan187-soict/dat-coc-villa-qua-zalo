/**
 * RAM Frame Wiper — Zero-Image compliance.
 * Wipes OffscreenCanvas pixel buffers and zeroes memory in finally blocks.
 * NEVER persist frame data to disk, IndexedDB, localStorage, or cloud.
 */

export interface DecodeResult<T> {
  data: T;
  wiped: boolean;
}

/** Minimal 2D context surface used here (OffscreenCanvasRenderingContext2D satisfies it). */
export type PixelContext = Pick<
  OffscreenCanvasRenderingContext2D,
  "clearRect" | "getImageData" | "putImageData"
>;

/** Minimal canvas surface (OffscreenCanvas satisfies it). */
export interface PixelCanvas {
  readonly width: number;
  readonly height: number;
  getContext(contextId: "2d"): PixelContext | null;
}

/** Decoder over raw RGBA pixels, e.g. the WASM QR decoder. Must not retain `pixels`. */
export type PixelDecoder<T> = (pixels: Uint8ClampedArray, width: number, height: number) => T;

/**
 * Reads the frame ONCE via getImageData (a pixel copy), hands that copy to decodeFn and
 * zero-fills it plus the canvas in finally — also when decodeFn throws. decodeFn never gets
 * the context, so it cannot create extra pixel copies that would escape the wipe.
 */
export async function withRAMWipe<T>(
  canvas: PixelCanvas,
  decodeFn: PixelDecoder<T>
): Promise<DecodeResult<T>> {
  const ctx = canvas.getContext("2d");
  if (!ctx) {
    throw new Error("Failed to get OffscreenCanvas 2D context");
  }

  const { width, height } = canvas;
  let frame: ImageData | undefined;
  try {
    frame = ctx.getImageData(0, 0, width, height);
    return { data: decodeFn(frame.data, width, height), wiped: true };
  } finally {
    frame?.data.fill(0);
    wipeCanvas(ctx, width, height);
  }
}

export function wipeCanvas(ctx: PixelContext, width: number, height: number): void {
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
  decodeFn: PixelDecoder<T>
): Promise<DecodeResult<T>> {
  let data: T;
  try {
    data = decodeFn(imageData.data, imageData.width, imageData.height);
  } finally {
    imageData.data.fill(0);
  }

  return { data, wiped: true };
}
