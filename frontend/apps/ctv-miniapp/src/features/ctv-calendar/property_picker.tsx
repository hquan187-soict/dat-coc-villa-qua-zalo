/**
 * Step 1: pick a villa. Two-line rows (name, then rooms + address) so a CTV holding two villas in
 * one commune tells them apart; the screen keeps its title and its frame when nothing is assigned.
 */
import type { Property } from "@villasync/api-contract";

export function PropertyPicker({ properties, onPick }: { properties: Property[]; onPick: (p: Property) => void }) {
  return (
    <section>
      <h1 className="ctv-title">Chọn căn</h1>
      {properties.length === 0 ? (
        <p className="ctv-empty" role="status">
          Chưa có căn nào được giao cho bạn. Nhờ chủ nhà giao căn rồi mở lại.
        </p>
      ) : (
        <>
          <p className="ctv-sub">{properties.length} căn chủ nhà đã giao cho bạn</p>
          <ul className="ctv-picks">
            {properties.map((p) => (
              <li key={p.id}>
                <button type="button" className="ctv-pick" onClick={() => onPick(p)}>
                  <span className="ctv-pick-name">{p.name}</span>
                  <span className="ctv-pick-meta">
                    <b className="ctv-free">{p.roomCount}</b> phòng{p.address ? ` · ${p.address}` : ""}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}
