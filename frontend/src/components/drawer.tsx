"use client";

import { useEffect, useId, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { IconX } from "./icons";

interface DrawerProps {
  open: boolean;
  title: string;
  eyebrow?: string;
  description?: string;
  width?: "md" | "lg";
  footer?: React.ReactNode;
  onClose: () => void;
  children: React.ReactNode;
}

export function Drawer({
  open,
  title,
  eyebrow,
  description,
  width = "md",
  footer,
  onClose,
  children,
}: DrawerProps) {
  const titleId = useId();
  const descId = useId();
  const panelRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const onCloseRef = useRef(onClose);
  const [mounted, setMounted] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);

  useEffect(() => {
    if (!open || !mounted) return;
    const prevOverflow = document.body.style.overflow;
    const previousActive = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    document.body.style.overflow = "hidden";
    if (!panelRef.current?.contains(document.activeElement)) {
      closeRef.current?.focus();
    }

    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        onCloseRef.current();
        return;
      }
      if (e.key !== "Tab" || !panelRef.current) return;
      const nodes = panelRef.current.querySelectorAll<HTMLElement>(
        'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      if (nodes.length === 0) return;
      const first = nodes[0];
      const last = nodes[nodes.length - 1];
      if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = prevOverflow;
      if (previousActive && document.contains(previousActive)) {
        previousActive.focus();
      }
    };
  }, [open, mounted]);

  if (!open || !mounted) return null;

  const wClass = width === "lg" ? "max-w-[600px]" : "max-w-[500px]";

  return createPortal(
    <div className="fixed inset-0 z-[70] flex justify-end">
      <div
        className="absolute inset-0 animate-fade bg-slate-900/40 backdrop-blur-[2px]"
        onClick={() => onCloseRef.current()}
        aria-hidden="true"
      />
      <aside
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={description ? descId : undefined}
        className={`relative z-10 flex h-full w-full ${wClass} flex-col border-l border-line bg-surface shadow-2xl`}
      >
        <div className="flex items-start justify-between gap-4 border-b border-line px-5 py-4">
          <div className="min-w-0">
            {eyebrow && (
              <p className="text-[11px] font-semibold uppercase tracking-[0.08em] text-muted">{eyebrow}</p>
            )}
            <h2 id={titleId} className="mt-0.5 truncate text-base font-semibold text-ink">
              {title}
            </h2>
            {description && (
              <p id={descId} className="mt-0.5 text-xs text-muted">
                {description}
              </p>
            )}
          </div>
          <button
            ref={closeRef}
            type="button"
            onClick={() => onCloseRef.current()}
            aria-label="Tutup panel"
            className="grid h-8 w-8 shrink-0 place-items-center rounded-lg text-muted transition hover:bg-subtle hover:text-ink"
          >
            <IconX size={16} />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-5">{children}</div>
        {footer && (
          <div className="flex flex-wrap items-center justify-end gap-2.5 border-t border-line bg-subtle/40 px-5 py-3.5">
            {footer}
          </div>
        )}
      </aside>
    </div>,
    document.body,
  );
}
