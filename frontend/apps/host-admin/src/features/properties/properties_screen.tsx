"use client";
/**
 * Property list for the Host: every villa with its rooms and the address the residence report
 * prints; create, edit name + address, and open/close individual rooms. room_count is fixed.
 */
import { useEffect, useState } from "react";
import { createProperty, listProperties, updateProperty, type ApiClient, type Property } from "@villasync/api-contract";
import { adminErrorMessage } from "../shared/admin_error_message";
import { BUTTON_PRIMARY, TH } from "../shared/control_classes";
import { ListEmpty, ListError, ListLoading } from "../shared/list_states";
import { PropertyForm, type FormData } from "./property_form";
import { PropertyRoomsEditor } from "./property_rooms_editor";
import { PropertyRow } from "./property_row";

type Mode =
  | { kind: "idle" }
  | { kind: "create" }
  | { kind: "edit"; property: Property }
  | { kind: "rooms"; property: Property };

/** The line under the title: totals summed from the rows, then the one thing that needs doing. */
function Summary({ list }: { list: Property[] }) {
  const rooms = list.reduce((n, p) => n + p.roomCount, 0);
  const missing = list.filter((p) => p.address === "").length;
  return (
    <p className="text-slate-700">
      {list.length} căn, {rooms} phòng.
      {missing > 0 ? <span className="font-semibold text-slate-900"> {missing} căn chưa có địa chỉ: báo cáo lưu trú sẽ thiếu địa chỉ nơi ở.</span> : null}
    </p>
  );
}

export function PropertiesScreen({ api }: { api: ApiClient }) {
  const [properties, setProperties] = useState<Property[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [mode, setMode] = useState<Mode>({ kind: "idle" });

  useEffect(() => {
    let cancelled = false;
    listProperties(api)
      .then((list) => !cancelled && setProperties(list))
      .catch((e: unknown) => !cancelled && setError(adminErrorMessage(e, "Không tải được danh sách căn.")));
    return () => { cancelled = true; };
  }, [api, reload]);

  useEffect(() => {
    if (mode.kind === "idle") return;
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setMode({ kind: "idle" }); };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mode.kind]);

  const refresh = () => { setMode({ kind: "idle" }); setReload((n) => n + 1); };
  const retry = () => { setError(null); setReload((n) => n + 1); };

  const handleCreate = async (data: FormData) => {
    await createProperty(api, { name: data.name, roomCount: data.roomCount, address: data.address });
    refresh();
  };

  const handleUpdate = async (id: number, data: FormData) => {
    await updateProperty(api, id, { name: data.name, address: data.address });
    refresh();
  };

  return (
    <section className="space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h1 className="text-2xl font-bold">Căn hộ / Villa</h1>
          {properties && properties.length > 0 ? <Summary list={properties} /> : null}
        </div>
        {mode.kind === "idle" ? (
          <button type="button" onClick={() => setMode({ kind: "create" })} className={BUTTON_PRIMARY}>+ Thêm căn</button>
        ) : null}
      </div>

      {mode.kind === "create" ? (
        <PropertyForm mode="create" onSubmit={handleCreate} onCancel={() => setMode({ kind: "idle" })} />
      ) : null}

      {error ? <ListError message={error} onRetry={retry} /> : null}
      {!properties && !error ? <ListLoading /> : null}
      {properties && properties.length === 0 ? <ListEmpty>Chưa có căn nào. Bấm &quot;+ Thêm căn&quot; để tạo.</ListEmpty> : null}
      {properties && properties.length > 0 ? (
        <div className="overflow-x-auto">
          <table className="min-w-full border-collapse">
            <thead>
              <tr className="border-b border-slate-200">
                <th className={TH}>Căn</th>
                <th className={TH}>Phòng</th>
                <th className={TH}><span className="sr-only">Thao tác</span></th>
              </tr>
            </thead>
            <tbody>
              {properties.map((p) => {
                const isEdit = mode.kind === "edit" && mode.property.id === p.id;
                const isRooms = mode.kind === "rooms" && mode.property.id === p.id;
                const panel = isEdit ? (
                  <PropertyForm
                    key={`edit-${p.id}`}
                    mode="edit"
                    initial={{ name: p.name, roomCount: p.roomCount, address: p.address }}
                    onSubmit={(d) => handleUpdate(p.id, d)}
                    onCancel={() => setMode({ kind: "idle" })}
                  />
                ) : isRooms ? (
                  <PropertyRoomsEditor key={`rooms-${p.id}`} api={api} property={p} onSaved={refresh} onCancel={() => setMode({ kind: "idle" })} />
                ) : null;
                return (
                  <PropertyRow
                    key={p.id}
                    property={p}
                    editing={isEdit || isRooms}
                    panel={panel}
                    onEdit={() => setMode({ kind: "edit", property: p })}
                    onEditRooms={() => setMode({ kind: "rooms", property: p })}
                  />
                );
              })}
            </tbody>
          </table>
        </div>
      ) : null}
    </section>
  );
}
