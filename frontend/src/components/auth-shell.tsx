"use client";

import { IconAlertTriangle } from "./icons";

/**
 * Logo PNG transparan Ranah — digunakan di sidebar, mobile header, dan halaman autentikasi.
 */
export function BrandMark({
  size = "md",
}: {
  size?: "sm" | "md" | "lg";
}) {
  const box = {
    sm: "h-8 w-8 rounded-lg p-1",
    md: "h-9 w-9 rounded-xl p-1",
    lg: "h-11 w-11 rounded-2xl p-1.5",
  }[size];

  const px = { sm: 24, md: 28, lg: 32 }[size];

  return (
    <span
      className={`inline-grid shrink-0 place-items-center border border-line bg-white shadow-xs ${box}`}
    >
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        src="/ranah-logo.png"
        alt="Logo Ranah"
        width={px}
        height={px}
        className="h-full w-full object-contain"
      />
    </span>
  );
}

interface AuthShellProps {
  title: string;
  subtitle?: string;
  eyebrow?: string;
  children: React.ReactNode;
  footerNote?: string;
  belowCard?: React.ReactNode;
}

export function AuthShell({ title, subtitle, eyebrow, children, footerNote, belowCard }: AuthShellProps) {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-canvas px-4 py-10 sm:px-6">
      <div className="enter-up w-full max-w-[440px]">
        {/* Brand identity */}
        <div className="mb-7 flex flex-col items-center text-center">
          <div className="flex items-center gap-3">
            <BrandMark size="lg" />
            <div className="text-left">
              <p className="text-[20px] font-semibold leading-tight tracking-[-0.025em] text-ink">
                Ranah
              </p>
              <p className="text-[11.5px] font-medium text-muted">Sistem Manajemen SDM</p>
            </div>
          </div>
        </div>

        {/* Single centered card */}
        <main className="rounded-2xl border border-line bg-surface p-7 shadow-card sm:p-8">
          {eyebrow && (
            <div className="mb-3 inline-flex items-center gap-1.5 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-medium text-emerald-800">
              <span className="h-1.5 w-1.5 rounded-full bg-accent" aria-hidden="true" />
              <span>{eyebrow}</span>
            </div>
          )}

          <h1 className="text-[22px] font-semibold leading-snug tracking-[-0.02em] text-ink">
            {title}
          </h1>
          {subtitle && (
            <p className="mt-1.5 text-[13.5px] leading-relaxed text-muted">{subtitle}</p>
          )}

          <div className="mt-6">{children}</div>
        </main>

        {belowCard && <div className="mt-4">{belowCard}</div>}

        {/* Quiet footer */}
        {footerNote && (
          <p className="mt-5 px-2 text-center text-xs leading-relaxed text-muted">{footerNote}</p>
        )}
        <p className="mt-4 text-center text-[11.5px] text-faint">
          © {new Date().getFullYear()} Ranah · Portal Internal Perusahaan
        </p>
      </div>
    </div>
  );
}

export function FormError({ message }: { message?: string | null }) {
  if (!message) return null;
  return (
    <div
      role="alert"
      className="flex items-start gap-2.5 rounded-xl border border-red-200 bg-red-50 px-3.5 py-3 text-[13px] text-red-800"
    >
      <IconAlertTriangle size={16} className="mt-0.5 shrink-0 text-red-600" />
      <span className="leading-relaxed">{message}</span>
    </div>
  );
}
