import type { ReactNode } from "react";
import Link from "next/link";
import { IconAlertTriangle, IconCheckCircle, IconChevronLeft, IconChevronRight, IconInfo, IconX } from "./icons";

/* ---------------------------------- tones --------------------------------- */

export type Tone = "brand" | "success" | "warning" | "danger" | "info" | "neutral";

const TONE_BADGE: Record<Tone, string> = {
  brand: "border-emerald-200 bg-emerald-50 text-emerald-800",
  info: "border-teal-200 bg-teal-50 text-teal-800",
  success: "border-emerald-200 bg-emerald-50 text-emerald-700",
  warning: "border-amber-200 bg-amber-50 text-amber-800",
  danger: "border-red-200 bg-red-50 text-red-700",
  neutral: "border-line bg-subtle text-muted",
};

const TONE_ALERT: Record<Tone, string> = {
  brand: "border-emerald-200 bg-emerald-50/80 text-emerald-900",
  info: "border-zinc-200 bg-subtle text-ink",
  success: "border-emerald-200 bg-emerald-50 text-emerald-900",
  warning: "border-amber-200 bg-amber-50 text-amber-900",
  danger: "border-red-200 bg-red-50 text-red-800",
  neutral: "border-line bg-subtle text-ink",
};

const TONE_DOT: Record<Tone, string> = {
  brand: "bg-accent",
  info: "bg-teal-500",
  success: "bg-emerald-500",
  warning: "bg-amber-500",
  danger: "bg-red-500",
  neutral: "bg-zinc-400",
};

export function statusTone(value: string): Tone {
  switch (value) {
    case "ACTIVE":
    case "PRESENT":
    case "APPROVED":
    case "LOCKED":
    case "VERIFIED":
    case "CALCULATED":
      return "success";
    case "PROBATION":
    case "LATE":
    case "PENDING_ACTIVATION":
    case "PENDING_MANAGER":
    case "INCOMPLETE":
    case "WARNING":
      return "warning";
    case "TERMINATED":
    case "ABSENT":
    case "REJECTED":
    case "DISABLED":
    case "ERROR":
      return "danger";
    case "ON_LEAVE":
    case "PENDING_HR":
    case "INFO":
    case "WFH":
    case "FIELD":
      return "info";
    default:
      return "neutral";
  }
}

/* -------------------------------- page header ------------------------------ */

export function PageHeader({
  eyebrow,
  title,
  description,
  actions,
}: {
  eyebrow?: string;
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4 border-b border-line pb-6">
      <div className="min-w-0">
        {eyebrow && (
          <p className="mb-1.5 flex items-center gap-2 text-xs font-medium text-accent">
            <span className="h-1.5 w-1.5 rounded-full bg-accent" />
            {eyebrow}
          </p>
        )}
        <h1 className="text-[24px] font-semibold leading-tight tracking-[-0.02em] text-ink sm:text-[26px]">{title}</h1>
        {description && <div className="mt-1.5 max-w-3xl text-[13.5px] leading-relaxed text-muted">{description}</div>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}

/* --------------------------------- badges --------------------------------- */

export function StatusBadge({
  children,
  tone = "neutral",
  dot = false,
  className = "",
}: {
  children: ReactNode;
  tone?: Tone;
  dot?: boolean;
  className?: string;
}) {
  return (
    <span className={`badge ${TONE_BADGE[tone]} ${className}`}>
      {dot && <span className={`h-1.5 w-1.5 rounded-full ${TONE_DOT[tone]}`} aria-hidden="true" />}
      {children}
    </span>
  );
}

/* --------------------------------- avatars -------------------------------- */

export function initials(name: string): string {
  const clean = name.trim();
  if (!clean) return "?";
  const parts = clean.split(/\s+/).filter(Boolean);
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

export function Avatar({
  name,
  size = "md",
  tone = "brand",
}: {
  name: string;
  size?: "sm" | "md" | "lg" | "xl";
  tone?: "brand" | "neutral";
}) {
  const sizes = {
    sm: "h-8 w-8 text-[11px]",
    md: "h-10 w-10 text-xs",
    lg: "h-12 w-12 text-sm",
    xl: "h-16 w-16 text-lg",
  };
  const tones = {
    brand: "border-zinc-200 bg-ink text-white",
    neutral: "border-line bg-subtle text-ink",
  };
  return (
    <span
      className={`inline-grid shrink-0 place-items-center rounded-full border font-semibold tracking-wide ${sizes[size]} ${tones[tone]}`}
      aria-hidden="true"
    >
      {initials(name)}
    </span>
  );
}

/* ---------------------------------- cards --------------------------------- */

export function StatCard({
  label,
  value,
  hint,
  icon,
  tone = "brand",
}: {
  label: string;
  value: ReactNode;
  hint?: ReactNode;
  icon?: ReactNode;
  tone?: Tone;
}) {
  return (
    <div className="card p-5">
      <div className="flex items-start justify-between gap-3">
        <p className="text-xs font-medium text-muted">{label}</p>
        {icon && <span className={`grid h-9 w-9 place-items-center rounded-xl border ${TONE_BADGE[tone]}`}>{icon}</span>}
      </div>
      <p className="mt-3 text-[26px] font-semibold leading-none tracking-[-0.02em] text-ink tabular-nums">{value}</p>
      {hint && <p className="mt-2 text-xs leading-relaxed text-muted">{hint}</p>}
    </div>
  );
}

export function SectionHeading({
  title,
  description,
  action,
}: {
  title: string;
  description?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 className="text-base font-semibold tracking-tight text-ink">{title}</h2>
        {description && <p className="mt-0.5 text-[13px] text-muted">{description}</p>}
      </div>
      {action}
    </div>
  );
}

/* --------------------------------- alerts --------------------------------- */

const ALERT_ICON: Record<Tone, ReactNode> = {
  brand: <IconInfo size={18} />,
  info: <IconInfo size={18} />,
  success: <IconCheckCircle size={18} />,
  warning: <IconAlertTriangle size={18} />,
  danger: <IconAlertTriangle size={18} />,
  neutral: <IconInfo size={18} />,
};

export function Alert({
  tone = "info",
  title,
  children,
  onClose,
  className = "",
}: {
  tone?: Tone;
  title?: ReactNode;
  children: ReactNode;
  onClose?: () => void;
  className?: string;
}) {
  return (
    <div role={tone === "danger" ? "alert" : "status"} className={`flex items-start gap-3 rounded-xl border px-4 py-3.5 text-[13.5px] ${TONE_ALERT[tone]} ${className}`}>
      <span className="mt-0.5 shrink-0">{ALERT_ICON[tone]}</span>
      <div className="min-w-0 flex-1 leading-relaxed">
        {title && <p className="font-semibold">{title}</p>}
        <div className={title ? "mt-0.5 opacity-90" : ""}>{children}</div>
      </div>
      {onClose && (
        <button type="button" onClick={onClose} aria-label="Tutup pemberitahuan" className="shrink-0 rounded p-0.5 opacity-70 transition-opacity hover:opacity-100">
          <IconX size={15} />
        </button>
      )}
    </div>
  );
}

/* ------------------------------ empty states ------------------------------ */

export function EmptyState({
  icon,
  title,
  description,
  action,
}: {
  icon?: ReactNode;
  title: string;
  description?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-14 text-center">
      <span className="grid h-12 w-12 place-items-center rounded-2xl border border-line bg-subtle text-muted">
        {icon ?? <IconInfo size={22} />}
      </span>
      <p className="mt-4 text-sm font-semibold text-ink">{title}</p>
      {description && <p className="mt-1 max-w-sm text-[13px] leading-relaxed text-muted">{description}</p>}
      {action && <div className="mt-4">{action}</div>}
    </div>
  );
}

/* -------------------------------- pagination ------------------------------ */

export function Pagination({
  page,
  pages,
  total,
  onPrev,
  onNext,
  label,
}: {
  page: number;
  pages: number;
  total?: number;
  onPrev: () => void;
  onNext: () => void;
  label?: string;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line bg-subtle/40 px-4 py-3">
      <span className="text-xs text-muted">
        Halaman <span className="font-semibold text-ink tabular-nums">{page}</span> dari{" "}
        <span className="font-semibold text-ink tabular-nums">{pages}</span>
        {typeof total === "number" && (
          <>
            {" "}· <span className="font-semibold text-ink tabular-nums">{total}</span> {label ?? "data"}
          </>
        )}
      </span>
      <div className="flex items-center gap-2">
        <button type="button" className="btn-secondary btn-sm" disabled={page <= 1} onClick={onPrev}>
          <IconChevronLeft size={14} />
          Sebelumnya
        </button>
        <button type="button" className="btn-secondary btn-sm" disabled={page >= pages} onClick={onNext}>
          Berikutnya
          <IconChevronRight size={14} />
        </button>
      </div>
    </div>
  );
}

/* -------------------------------- skeletons ------------------------------- */

export function TableSkeleton({ cols = 5, rows = 5 }: { cols?: number; rows?: number }) {
  return (
    <>
      {Array.from({ length: rows }).map((_, row) => (
        <tr key={row}>
          {Array.from({ length: cols }).map((__, col) => (
            <td key={col} className="px-4 py-3.5">
              <div className="skeleton h-4 rounded-md" style={{ width: `${[70, 88, 60, 78, 52, 66][col % 6]}%` }} />
            </td>
          ))}
        </tr>
      ))}
    </>
  );
}

/* ------------------------------- info fields ------------------------------ */

export function InfoField({
  label,
  value,
  mono,
  icon,
  className = "",
}: {
  label: string;
  value: ReactNode;
  mono?: boolean;
  icon?: ReactNode;
  className?: string;
}) {
  return (
    <div className={className}>
      <dt className="flex items-center gap-1.5 text-xs font-medium text-muted">
        {icon}
        {label}
      </dt>
      <dd className={`mt-1 text-[13.5px] font-medium text-ink ${mono ? "tabular-nums" : ""}`}>{value}</dd>
    </div>
  );
}

/* --------------------------------- helpers -------------------------------- */

export function SearchField({
  value,
  onChange,
  placeholder,
  label,
  className = "",
}: {
  value: string;
  onChange: (value: string) => void;
  placeholder: string;
  label: string;
  className?: string;
}) {
  return (
    <div className={`relative ${className}`}>
      <span className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-faint">
        <IconSearchInline />
      </span>
      <input
        className="input pl-10"
        placeholder={placeholder}
        aria-label={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}

function IconSearchInline() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" aria-hidden="true">
      <circle cx="10.8" cy="10.8" r="6.3" />
      <path d="m16 16 4.3 4.3" />
    </svg>
  );
}

export function shortDate(value?: string | null): string {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return new Intl.DateTimeFormat("id-ID", { day: "2-digit", month: "short", year: "numeric" }).format(d);
}

export function dateTime(value?: string | null): string {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}

export function LinkButton({ href, children, variant = "secondary" }: { href: string; children: ReactNode; variant?: "primary" | "secondary" | "ghost" }) {
  const cls = variant === "primary" ? "btn-primary" : variant === "ghost" ? "btn-ghost" : "btn-secondary";
  return (
    <Link href={href} className={cls}>
      {children}
    </Link>
  );
}
