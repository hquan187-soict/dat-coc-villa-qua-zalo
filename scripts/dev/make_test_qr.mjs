// Writes a QR image in the CCCD format (7 pipe-separated fields, empty old-ID slot) for scanning
// with the Mini App camera. The person is synthetic: never put a real card's text here.
// Run: node scripts/dev/make_test_qr.mjs [outDir]   -> <outDir>/test_cccd_qr.png
import { outDir, requireFromAdmin } from "./dev_env.mjs";

const QRCode = requireFromAdmin("qrcode");
const text = "001099012345||Nguyễn Văn A|01011999|Nam|12 Hàng Bài, Hoàn Kiếm, Hà Nội|01012021";
const file = `${outDir("test_qr")}/test_cccd_qr.png`;
await QRCode.toFile(file, text, { width: 720, margin: 4, errorCorrectionLevel: "M" });
console.log("wrote", file);
