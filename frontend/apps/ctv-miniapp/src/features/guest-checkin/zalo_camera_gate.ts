/**
 * Opens the WASM camera path only after Zalo's own camera permission has been asked. A refusal
 * surfaces as NotAllowedError, the same name the browser uses, so the screen shows one message
 * for both. "unknown" (outside Zalo, or the SDK call failed) still tries the camera directly.
 */
import { createCameraFrameSource } from "./camera_frame_source";
import type { StreamingFrameSource } from "./scan_loop";

type Permission = "granted" | "denied" | "unknown";

export function zaloGatedCamera(
  requestPermission: () => Promise<Permission>,
  open: () => Promise<StreamingFrameSource> = createCameraFrameSource,
): () => Promise<StreamingFrameSource> {
  return async () => {
    if ((await requestPermission()) === "denied") {
      const denied = new Error("zalo_camera_denied");
      denied.name = "NotAllowedError";
      throw denied;
    }
    return open();
  };
}
