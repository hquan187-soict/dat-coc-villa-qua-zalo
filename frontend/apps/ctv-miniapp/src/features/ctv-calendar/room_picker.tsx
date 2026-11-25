/**
 * Room chips for the chosen range: only rooms free on every night are selectable. "Phòng N" is
 * 1-based. The heading carries the count that answers "có mấy phòng để chọn", and the hint says why
 * a chip is dim — a disabled control that does not explain itself reads as a broken one.
 */
interface Props {
  allowedRooms: number[];
  freeRooms: number[];
  selected: number[];
  onToggle: (room: number) => void;
}

export function RoomPicker({ allowedRooms, freeRooms, selected, onToggle }: Props) {
  const blocked = allowedRooms.length - freeRooms.length;
  return (
    <section>
      <h2 className="ctv-section-head">
        Chọn phòng
        <span className="ctv-section-meta">
          <b className={freeRooms.length > 0 ? "ctv-free" : "ctv-zero"}>{freeRooms.length}</b>/{allowedRooms.length} phòng trống cả khoảng
        </span>
      </h2>
      <div className="ctv-rooms" role="group" aria-label="Chọn phòng" aria-describedby="ctv-room-hint">
        {allowedRooms.map((room) => {
          const free = freeRooms.includes(room);
          const on = selected.includes(room);
          return (
            <button
              key={room}
              type="button"
              className={`ctv-room${on ? " ctv-room-on" : ""}`}
              aria-pressed={on}
              disabled={!free}
              onClick={() => onToggle(room)}
            >
              {`Phòng ${room + 1}`}
            </button>
          );
        })}
      </div>
      <p className="ctv-hint" id="ctv-room-hint" hidden={blocked === 0}>
        {blocked} phòng mờ: đã có người giữ hoặc đặt trong khoảng đêm này.
      </p>
    </section>
  );
}
