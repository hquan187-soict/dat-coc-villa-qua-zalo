/** Step 1: pick a villa. Large full-width buttons (thumb zone, ≥ 44px). */
import { Box, Button, Text } from "zmp-ui";
import type { Property } from "@villasync/api-contract";

export function PropertyPicker({ properties, onPick }: { properties: Property[]; onPick: (p: Property) => void }) {
  if (properties.length === 0) return <p role="status">Chưa có căn nào được giao cho bạn.</p>;
  return (
    <Box className="ctv-list">
      <Text.Title size="large">Chọn căn</Text.Title>
      {properties.map((p) => (
        <Button key={p.id} fullWidth size="large" variant="secondary" onClick={() => onPick(p)}>
          {p.name} · {p.roomCount} phòng
        </Button>
      ))}
    </Box>
  );
}
