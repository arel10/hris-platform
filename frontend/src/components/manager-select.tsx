"use client";

import { useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";
import { useDebouncedValue } from "@/lib/use-debounce";
import type { EmployeeListItem } from "@/lib/types";

interface ManagerSelectProps {
  id?: string;
  value: string;
  initialLabel?: string;
  excludeId?: string;
  onChange: (id: string, label: string) => void;
}

/**
 * Pencarian atasan langsung berbasis server (debounce + AbortController)
 * sehingga tetap akurat dan cepat walaupun jumlah karyawan > 500 orang.
 */
export function ManagerSelect({
  id = "manager-search",
  value,
  initialLabel = "",
  excludeId,
  onChange,
}: ManagerSelectProps) {
  const [query, setQuery] = useState(initialLabel);
  const [open, setOpen] = useState(false);
  const [options, setOptions] = useState<EmployeeListItem[]>([]);
  const [loading, setLoading] = useState(false);
  const debounced = useDebouncedValue(query.trim(), 250);
  const boxRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!value) {
      setQuery("");
    } else if (initialLabel) {
      setQuery(initialLabel);
    }
  }, [value, initialLabel]);

  useEffect(() => {
    const onDocClick = (e: MouseEvent) => {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onDocClick);
    return () => document.removeEventListener("mousedown", onDocClick);
  }, []);

  useEffect(() => {
    if (!open) return;
    const ctrl = new AbortController();
    const params = new URLSearchParams({ status: "ACTIVE", per_page: "20" });
    if (debounced) params.set("q", debounced);
    setLoading(true);
    api<EmployeeListItem[]>(`/employees?${params}`, { signal: ctrl.signal })
      .then((res) => {
        setOptions(excludeId ? res.data.filter((m) => m.id !== excludeId) : res.data);
      })
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") return;
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => ctrl.abort();
  }, [open, debounced, excludeId]);

  return (
    <div ref={boxRef} className="relative">
      <div className="relative">
        <input
          id={id}
          type="text"
          role="combobox"
          aria-expanded={open}
          aria-autocomplete="list"
          className="input pr-16"
          placeholder="Ketik nama atau kode atasan…"
          value={query}
          onFocus={() => setOpen(true)}
          onChange={(e) => {
            setQuery(e.target.value);
            setOpen(true);
            if (value) onChange("", "");
          }}
        />
        {value && (
          <button
            type="button"
            onClick={() => {
              setQuery("");
              onChange("", "");
            }}
            className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded px-2 py-1 font-mono text-xs text-muted hover:text-ink"
            aria-label="Hapus pilihan atasan"
          >
            Hapus
          </button>
        )}
      </div>

      {open && (
        <ul
          role="listbox"
          className="absolute z-30 mt-1 max-h-56 w-full overflow-y-auto rounded-lg border border-line bg-surface py-1 shadow-pop"
        >
          {loading ? (
            <li className="px-3.5 py-2.5 text-xs text-muted">Mencari karyawan aktif…</li>
          ) : options.length === 0 ? (
            <li className="px-3.5 py-2.5 text-xs text-muted">Tidak ada karyawan aktif yang cocok.</li>
          ) : (
            options.map((m) => {
              const label = `${m.employee_code} · ${m.full_name}`;
              return (
                <li key={m.id}>
                  <button
                    type="button"
                    className={`flex w-full items-center justify-between px-3.5 py-2 text-left text-sm transition-colors hover:bg-subtle ${
                      value === m.id ? "bg-brand-soft font-medium text-brand" : "text-ink"
                    }`}
                    onClick={() => {
                      setQuery(label);
                      onChange(m.id, label);
                      setOpen(false);
                    }}
                  >
                    <span className="truncate">{m.full_name}</span>
                    <span className="ml-2 shrink-0 font-mono text-xs text-muted">{m.employee_code}</span>
                  </button>
                </li>
              );
            })
          )}
        </ul>
      )}
    </div>
  );
}
