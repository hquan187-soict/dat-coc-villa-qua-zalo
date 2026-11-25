/**
 * In-RAM camera frame source for the zero-image scan path. Opens getUserMedia and exposes the live
 * <video> as a viewfinder. Each `grab` draws one frame onto a fresh OffscreenCanvas, hands back its
 * ImageData and wipes that canvas before returning; no canvas is kept between grabs. `close` stops
 * the camera. No image ever becomes a Blob, object URL, data URL, <img>, or file — nothing persists.
 */
import type { StreamingFrameSource } from "./scan_loop";

const CONSTRAINTS: MediaStreamConstraints = {
  video: { facingMode: "environment", width: { ideal: 1280 }, height: { ideal: 720 } },
};

interface Canvas2DContext {
  drawImage(image: CanvasImageSource, dx: number, dy: number, dw: number, dh: number): void;
  getImageData(sx: number, sy: number, sw: number, sh: number): ImageData;
  putImageData(imagedata: ImageData, dx: number, dy: number): void;
  clearRect(x: number, y: number, w: number, h: number): void;
}

interface FrameCanvas {
  width: number;
  height: number;
  getContext(contextId: "2d", options?: CanvasRenderingContext2DSettings): Canvas2DContext | null;
}

function createFrameCanvas(width: number, height: number): FrameCanvas {
  if (typeof OffscreenCanvas !== "undefined") {
    return new OffscreenCanvas(width, height);
  }
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  return canvas;
}

function stopCamera(stream: MediaStream, video: HTMLVideoElement): void {
  for (const track of stream.getTracks()) track.stop();
  video.srcObject = null;
  video.remove();
}

function wipeCanvas(canvas: FrameCanvas): void {
  if (canvas.width > 0 && canvas.height > 0) {
    const ctx = canvas.getContext("2d");
    if (ctx) {
      const blank = ctx.getImageData(0, 0, canvas.width, canvas.height);
      blank.data.fill(0);
      ctx.putImageData(blank, 0, 0);
      ctx.clearRect(0, 0, canvas.width, canvas.height);
    }
  }
  canvas.width = 0;
  canvas.height = 0;
}

/**
 * Open the rear camera and return a streaming frame source. Throws if the camera is unavailable.
 * Mounting `videoElement` in the DOM is the caller's job. Zero-filling the returned ImageData is
 * also the caller's job (decodeCccdQrFromFrame does it in `finally`).
 */
export async function createCameraFrameSource(): Promise<StreamingFrameSource> {
  const media = globalThis.navigator?.mediaDevices;
  if (!media?.getUserMedia) throw new Error("camera_unavailable");

  const stream = await media.getUserMedia(CONSTRAINTS);
  const video = document.createElement("video");
  video.playsInline = true;
  video.muted = true;
  video.autoplay = true;
  video.srcObject = stream;
  try {
    await video.play();
  } catch (e: unknown) {
    stopCamera(stream, video);
    throw e instanceof Error ? e : new Error("camera_play_failed");
  }

  let closed = false;
  return {
    videoElement: video,
    async grab(): Promise<ImageData> {
      if (closed) throw new Error("camera_closed");
      const width = video.videoWidth;
      const height = video.videoHeight;
      if (width === 0 || height === 0) throw new Error("camera_no_frame");
      const canvas = createFrameCanvas(width, height);
      try {
        const ctx = canvas.getContext("2d", { willReadFrequently: true });
        if (!ctx) throw new Error("canvas_2d_unavailable");
        ctx.drawImage(video, 0, 0, width, height);
        return ctx.getImageData(0, 0, width, height);
      } finally {
        wipeCanvas(canvas);
      }
    },
    close(): void {
      if (closed) return;
      closed = true;
      stopCamera(stream, video);
    },
  };
}
