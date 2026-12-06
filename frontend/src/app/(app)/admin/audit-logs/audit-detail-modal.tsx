"use client";

import { useState } from "react";
import { Modal } from "@/components/modal";
import { StatusBadge } from "@/components/ui";
import { IconShield } from "@/components/icons";
import {
  type AuditLog,
  ENTITY_META,
  formatActionTitle,
  formatFieldLabel,
  formatTimestamp,
  formatVal,
  toRecord,
} from "./audit-constants";

export function AuditDetailModal({
  log,
  onClose,
}: {
  log: AuditLog | null;
  onClose: () => void;
}) {
  const [showRawJson, setShowRawJson] = useState(false);

  const handleClose = () => {
    setShowRawJson(false);
    onClose();
  };

  return (
    <Modal
      open={log !== null}
      onClose={handleClose}
      title={log ? formatActionTitle(log.action) : "Detail Audit"}
      description={log ? `Kode aksi: ${log.action}` : undefined}
      icon={<IconShield size={17} />}
      size="lg"
      footer={
        <button type="button" onClick={handleClose} className="btn-primary">
          Tutup
        </button>
      }
    >
      {log && (
        <AuditDetailBody
          log={log}
          showRawJson={showRawJson}
          onToggleRawJson={() => setShowRawJson((v) => !v)}
        />
      )}
    </Modal>
  );
}

function AuditDetailBody({
  log,
  showRawJson,
  onToggleRawJson,
}: {
  log: AuditLog;
  showRawJson: boolean;
  onToggleRawJson: () => void;
}) {
  const ts = formatTimestamp(log.created_at);
  const entityInfo = ENTITY_META[log.entity_type] ?? {
    label: log.entity_type,
    tone: "neutral" as const,
  };
  const oldRec = toRecord(log.old_values);
  const newRec = toRecord(log.new_values);
  const allKeys = Array.from(
    new Set([...(oldRec ? Object.keys(oldRec) : []), ...(newRec ? Object.keys(newRec) : [])]),
  );
  const hasDiff = Boolean(oldRec && newRec && allKeys.length > 0);
  const hasSinglePayload = !hasDiff && allKeys.length > 0;

  return (
    <div className="space-y-5">
      <div className="grid gap-3 rounded-xl border border-line bg-canvas p-4 sm:grid-cols-2">
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Pelaku</p>
          <p className="mt-0.5 text-[13.5px] font-medium text-ink">
            {log.actor_email ?? "Sistem otomatis"}
          </p>
        </div>
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Waktu Kejadian</p>
          <p className="mt-0.5 font-mono text-[13px] text-ink">
            {ts.date}, {ts.time}
          </p>
        </div>
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Kategori &amp; Prioritas</p>
          <div className="mt-1 flex flex-wrap items-center gap-2">
            <StatusBadge tone={entityInfo.tone}>{entityInfo.label}</StatusBadge>
            <StatusBadge tone={log.severity === "HIGH" ? "danger" : "neutral"}>
              {log.severity === "HIGH" ? "Prioritas Tinggi" : "Normal"}
            </StatusBadge>
          </div>
        </div>
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Alamat IP</p>
          <p className="mt-0.5 font-mono text-[13px] text-ink">{log.ip_address ?? "—"}</p>
        </div>
        {log.entity_id && (
          <div className="sm:col-span-2">
            <p className="text-[11px] font-medium uppercase tracking-wider text-faint">ID Objek</p>
            <p className="mt-0.5 break-all font-mono text-[12px] text-muted">{log.entity_id}</p>
          </div>
        )}
      </div>

      {hasDiff ? (
        <div className="space-y-2">
          <p className="text-[13px] font-semibold text-ink">Perbandingan Perubahan Data</p>
          <div className="overflow-hidden rounded-xl border border-line">
            <table className="w-full text-left text-[13px]">
              <thead className="border-b border-line bg-subtle/70 text-[11px] font-semibold uppercase tracking-wider text-muted">
                <tr>
                  <th className="px-3.5 py-2.5">Kolom</th>
                  <th className="px-3.5 py-2.5">Sebelum</th>
                  <th className="px-3.5 py-2.5">Sesudah</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {allKeys.map((k) => {
                  const before = formatVal(oldRec?.[k], k);
                  const after = formatVal(newRec?.[k], k);
                  const changed = before !== after;
                  return (
                    <tr key={k} className={changed ? "bg-surface" : "bg-canvas/40"}>
                      <td className="px-3.5 py-2.5 font-medium text-ink">{formatFieldLabel(k)}</td>
                      <td className="px-3.5 py-2.5 text-muted">
                        <span
                          className={
                            changed && before !== "—"
                              ? "rounded bg-red-50 px-1.5 py-0.5 text-red-700"
                              : ""
                          }
                        >
                          {before}
                        </span>
                      </td>
                      <td className="px-3.5 py-2.5 text-ink">
                        <span
                          className={
                            changed && after !== "—"
                              ? "rounded bg-emerald-50 px-1.5 py-0.5 font-medium text-emerald-800"
                              : ""
                          }
                        >
                          {after}
                        </span>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      ) : hasSinglePayload ? (
        <div className="space-y-2">
          <p className="text-[13px] font-semibold text-ink">Detail Data Tercatat</p>
          <div className="overflow-hidden rounded-xl border border-line">
            <table className="w-full text-left text-[13px]">
              <tbody className="divide-y divide-line">
                {allKeys.map((k) => {
                  const val = formatVal((newRec ?? oldRec)?.[k], k);
                  return (
                    <tr key={k}>
                      <td className="w-2/5 bg-subtle/60 px-3.5 py-2.5 font-medium text-muted">
                        {formatFieldLabel(k)}
                      </td>
                      <td className="break-words px-3.5 py-2.5 text-ink">{val}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      ) : (
        <p className="rounded-xl border border-line bg-canvas px-4 py-3 text-[13px] text-muted">
          Tidak ada detail perubahan data tambahan untuk aktivitas ini.
        </p>
      )}

      {(log.old_values !== null || log.new_values !== null) && (
        <div className="border-t border-line pt-3">
          <button
            type="button"
            onClick={onToggleRawJson}
            className="text-xs font-medium text-muted underline underline-offset-4 hover:text-ink"
          >
            {showRawJson ? "Sembunyikan data JSON mentah" : "Lihat data JSON mentah (teknis)"}
          </button>

          {showRawJson && (
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              <div>
                <p className="mb-1 text-[11px] font-medium uppercase tracking-wider text-faint">
                  Nilai Sebelum
                </p>
                <pre className="max-h-56 overflow-auto rounded-xl border border-line bg-canvas p-3 font-mono text-[11.5px] leading-relaxed text-ink">
                  {log.old_values ? JSON.stringify(log.old_values, null, 2) : "—"}
                </pre>
              </div>
              <div>
                <p className="mb-1 text-[11px] font-medium uppercase tracking-wider text-faint">
                  Nilai Sesudah
                </p>
                <pre className="max-h-56 overflow-auto rounded-xl border border-line bg-canvas p-3 font-mono text-[11.5px] leading-relaxed text-ink">
                  {log.new_values ? JSON.stringify(log.new_values, null, 2) : "—"}
                </pre>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
