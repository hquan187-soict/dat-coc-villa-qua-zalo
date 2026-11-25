/** Live camera viewfinder shown while a CCCD scan runs. It only displays the stream, never a capture. */
import { useEffect, useRef } from "react";
import { Box, Button } from "zmp-ui";

interface Props {
  video: HTMLVideoElement;
  onCancel: () => void;
}

export function ViewfinderOverlay({ video, onCancel }: Props) {
  const stage = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const host = stage.current;
    if (!host) return;
    video.classList.add("ctv-viewfinder-video");
    host.prepend(video); // under the aiming frame
    return () => video.remove();
  }, [video]);

  return (
    <Box p={4} className="ctv-screen ctv-viewfinder">
      <h1 className="ctv-title">Quét CCCD</h1>
      <div className="ctv-viewfinder-stage" ref={stage}>
        <div className="ctv-viewfinder-frame" aria-hidden="true" />
      </div>
      <p className="ctv-viewfinder-hint" role="status">Đưa mã QR trên thẻ vào khung</p>
      <p className="ctv-summary">CCCD gắn chip: mã QR ở mặt trước. Thẻ Căn cước mới: mặt sau.</p>
      <div className="ctv-thumb-bar">
        <Button fullWidth size="large" variant="secondary" onClick={onCancel}>Hủy</Button>
      </div>
    </Box>
  );
}
