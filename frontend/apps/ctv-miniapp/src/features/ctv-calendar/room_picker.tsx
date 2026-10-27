/** Room chips for the chosen range: only rooms free on every night are selectable. "Phòng N" is 1-based. */
interface Props {
  allowedRooms: number[];
  freeRooms: number[];
  selected: number[];
  onToggle: (room: number) => void;
}

export function RoomPicker({ allowedRooms, freeRooms, selected, onToggle }: Props) {
  return (
    <div className="ctv-rooms" role="group" aria-label="Chọn phòng">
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
  );
}
