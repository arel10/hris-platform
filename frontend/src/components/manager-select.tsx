"use client";

import { useEffect, useId, useRef, useState } from "react";
import { api, ApiError } from "@/lib/api";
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
  const listId = useId();
  const [query, setQuery] = useState(initialLabel);
  const [open, setOpen] = useState(false);
  const [options, setOptions] = useState<EmployeeListItem[]>([]);
  const [activeIndex, setActiveIndex] = useState(-1);
  const [loading, setLoading] = useState(false);
  const [fetchErr, setFetchErr] = useState<string | null>(null);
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
    const body: Record<string, string | number> = { status: "ACTIVE", per_page: 20, page: 1 };
    if (debounced) body.q = debounced;
    setLoading(true);
    setFetchErr(null);
    api<EmployeeListItem[]>("/employees/search", { method: "POST", body, signal: ctrl.signal })
      .then((res) => {
        const list = excludeId ? res.data.filter((m) => m.id !== excludeId) : res.data;
        setOptions(list);
        setActiveIndex(list.length > 0 ? 0 : -1);
      })
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") return;
        setOptions([]);
        setActiveIndex(-1);
        setFetchErr(err instanceof ApiError ? err.message : "Gagal mencari daftar atasan.");
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    return () => ctrl.abort();
  }, [open, debounced, excludeId]);

  function selectOption(m: EmployeeListItem) {
    const label = `${m.employee_code} · ${m.full_name}`;
    setQuery(label);
    onChange(m.id, label);
    setOpen(false);
    setActiveIndex(-1);
  }

  function handleKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (!open) {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        setOpen(true);
      }
      return;
    }
    if (e.key === "Escape") {
      e.preventDefault();
      setOpen(false);
    } else if (e.key === "ArrowDown") {
      e.preventDefault();
      setActiveIndex((i) => (options.length === 0 ? -1 : (i + 1) % options.length));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActiveIndex((i) => (options.length === 0 ? -1 : (i - 1 + options.length) % options.length));
    } else if (e.key === "Enter" && activeIndex >= 0 && options[activeIndex]) {
      e.preventDefault();
      selectOption(options[activeIndex]);
    }
  }

  return (
    <div ref={boxRef} className="relative">
      <div className="relative">
        <input
          id={id}
          type="text"
          role="combobox"
          aria-expanded={open}
          aria-controls={open ? listId : undefined}
          aria-activedescendant={open && activeIndex >= 0 && options[activeIndex] ? `${listId}-opt-${options[activeIndex].id}` : undefined}
          aria-autocomplete="list"
          className="input pr-16"
          placeholder="Ketik nama atau kode atasan…"
          value={query}
          onFocus={() => setOpen(true)}
          onKeyDown={handleKeyDown}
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
          id={listId}
          role="listbox"
          className="absolute z-30 mt-1 max-h-56 w-full overflow-y-auto rounded-lg border border-line bg-surface py-1 shadow-pop"
        >
          {loading ? (
            <li className="px-3.5 py-2.5 text-xs text-muted">Mencari karyawan aktif…</li>
          ) : fetchErr ? (
            <li className="px-3.5 py-2.5 text-xs text-red-600">{fetchErr}</li>
          ) : options.length === 0 ? (
            <li className="px-3.5 py-2.5 text-xs text-muted">Tidak ada karyawan aktif yang cocok.</li>
          ) : (
            options.map((m, idx) => (
              <li
                key={m.id}
                id={`${listId}-opt-${m.id}`}
                role="option"
                aria-selected={value === m.id}
                onMouseEnter={() => setActiveIndex(idx)}
                onMouseDown={(e) => {
                  e.preventDefault();
                  selectOption(m);
                }}
                className={`flex w-full cursor-pointer items-center justify-between px-3.5 py-2 text-left text-sm transition-colors ${
                  idx === activeIndex ? "bg-subtle" : ""
                } ${value === m.id ? "bg-brand-soft font-medium text-brand" : "text-ink"}`}
              >
                <span className="truncate">{m.full_name}</span>
                <span className="ml-2 shrink-0 font-mono text-xs text-muted">{m.employee_code}</span>
              </li>
            ))
          )}
        </ul>
      )}
    </div>
  );
}
