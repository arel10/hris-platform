"use client";

import { useEffect, useState } from "react";

export function BrandMark({ inverted = false }: { inverted?: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`inline-grid h-9 w-9 shrink-0 place-items-center rounded-lg border ${
        inverted
          ? "border-white/15 bg-inv-surface text-white"
          : "border-ink/15 bg-ink text-white"
      }`}
    >
      <svg width="18" height="18" viewBox="0 0 20 20" fill="none">
        <rect x="3" y="3" width="3.5" height="14" rx="1" fill="currentColor" />
        <rect x="13.5" y="3" width="3.5" height="14" rx="1" fill="currentColor" />
        <rect x="6.5" y="8.25" width="7" height="3.5" rx="1" fill="#a1ffcb" />
      </svg>
    </span>
  );
}

const VERIFICATION_STAGES = [
  {
    step: "01",
    name: "Kredensial Argon2id",
    detail: "64 MB · 3 iterasi · kunci otomatis 5× gagal",
    badge: "Terverifikasi",
  },
  {
    step: "02",
    name: "Verifikasi TOTP 2FA",
    detail: "RFC 6238 · anti-replay · 8 recovery code",
    badge: "Wajib role sensitif",
  },
  {
    step: "03",
    name: "Resolusi Scope RBAC",
    detail: "47 izin granular · audit append-only aktif",
    badge: "Sesi penuh",
  },
] as const;

const ROLE_SCOPES = [
  { role: "SUPER_ADMIN", scope: "ALL", policy: "2FA wajib" },
  { role: "HR", scope: "ALL", policy: "2FA wajib" },
  { role: "FINANCE", scope: "LIMITED", policy: "2FA wajib" },
  { role: "MANAGER", scope: "DIRECT_REPORTS", policy: "2FA opsional" },
] as const;

function SecurityGatePreview() {
  const [active, setActive] = useState(0);
  const [paused, setPaused] = useState(false);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    if (mq.matches) {
      setPaused(true);
      return;
    }
    if (paused) return;
    const id = window.setInterval(() => {
      setActive((i) => (i + 1) % VERIFICATION_STAGES.length);
    }, 3200);
    return () => window.clearInterval(id);
  }, [paused]);

  return (
    <div className="enter-up-delay rounded-2xl border border-white/12 bg-inv-surface/90 p-5">
      <div className="flex items-center justify-between border-b border-white/10 pb-3.5">
        <div className="flex items-center gap-2.5">
          <span className="h-2 w-2 rounded-full bg-mint" aria-hidden="true" />
          <span className="font-mono text-[13px] font-medium text-white">
            Gerbang Autentikasi &amp; RBAC
          </span>
        </div>
        <button
          type="button"
          onClick={() => setPaused((v) => !v)}
          aria-pressed={paused}
          className="inline-flex min-h-8 items-center gap-1.5 rounded-md border border-white/15 px-2.5 font-mono text-[13px] text-inv-muted transition-colors hover:border-white/30 hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mint"
        >
          {paused ? "Putar" : "Jeda"}
        </button>
      </div>

      {/* 3-stage live verification pipeline */}
      <ol className="mt-4 space-y-2" aria-label="Tahapan verifikasi sesi">
        {VERIFICATION_STAGES.map((item, idx) => {
          const isCurrent = idx === active;
          return (
            <li
              key={item.step}
              onClick={() => setActive(idx)}
              className={`flex cursor-pointer items-center justify-between gap-3 rounded-xl border px-3.5 py-2.5 transition-colors duration-200 ${
                isCurrent
                  ? "border-mint/45 bg-white/[0.06]"
                  : "border-white/8 bg-transparent hover:border-white/18"
              }`}
            >
              <div className="flex min-w-0 items-center gap-3">
                <span
                  className={`font-mono text-[13px] font-medium ${
                    isCurrent ? "text-mint" : "text-inv-muted"
                  }`}
                >
                  {item.step}
                </span>
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium text-white">{item.name}</p>
                  <p className="truncate font-mono text-[13px] text-inv-muted">{item.detail}</p>
                </div>
              </div>
              <span
                className={`shrink-0 rounded-full px-2.5 py-0.5 font-mono text-[13px] ${
                  isCurrent
                    ? "bg-mint text-ink font-medium"
                    : "border border-white/12 text-inv-muted"
                }`}
              >
                {item.badge}
              </span>
            </li>
          );
        })}
      </ol>

      {/* Real RBAC matrix snapshot */}
      <div className="mt-4 border-t border-white/10 pt-4">
        <div className="mb-2 flex items-center justify-between font-mono text-[13px] text-inv-muted">
          <span>Matriks akses aktif</span>
          <span>HttpOnly · SameSite=Lax</span>
        </div>
        <div className="grid grid-cols-2 gap-2">
          {ROLE_SCOPES.map((r) => (
            <div
              key={r.role}
              className="flex items-center justify-between rounded-lg border border-white/10 bg-inv-bg/70 px-3 py-2"
            >
              <span className="truncate font-mono text-[13px] text-white">{r.role}</span>
              <span className="ml-2 shrink-0 font-mono text-[13px] text-mint">{r.scope}</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

interface AuthShellProps {
  title: string;
  subtitle?: string;
  eyebrow?: string;
  children: React.ReactNode;
  footerNote?: string;
}

export function AuthShell({ title, subtitle, eyebrow, children, footerNote }: AuthShellProps) {
  return (
    <div className="grid min-h-screen bg-white lg:grid-cols-[1.08fr_1fr]">
      {/* Left editorial showcase panel (desktop) */}
      <aside className="auth-grid-bg relative hidden flex-col justify-between bg-inv-bg p-10 text-white lg:flex xl:p-14">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-3">
            <BrandMark inverted />
            <span className="text-[18px] font-medium tracking-[-0.02em] text-white">
              HRIS Platform
            </span>
          </div>
          <span className="rounded-full border border-white/15 px-3 py-1 font-mono text-[13px] text-inv-muted">
            v1.0 · Internal
          </span>
        </div>

        <div className="my-auto py-8">
          <div className="mb-7 max-w-lg">
            <h2 className="text-[32px] font-medium leading-[1.15] tracking-[-0.03em] text-white xl:text-[38px]">
              Kendali akses dan data karyawan{" "}
              <span className="text-inv-muted">dalam satu sistem.</span>
            </h2>
          </div>
          <SecurityGatePreview />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-white/12 pt-5 font-mono text-[13px] text-inv-muted">
          <span>Enkripsi AES-256-GCM</span>
          <span>Audit log append-only</span>
          <span>Kepatuhan UU PDP</span>
        </div>
      </aside>

      {/* Right auth form column */}
      <div className="flex min-h-screen flex-col bg-white">
        <header className="flex items-center justify-between border-b border-zinc-200 px-6 py-4 lg:hidden">
          <div className="flex items-center gap-2.5">
            <BrandMark />
            <span className="text-[17px] font-medium tracking-[-0.02em] text-ink">
              HRIS Platform
            </span>
          </div>
          <span className="font-mono text-[13px] text-muted">Internal</span>
        </header>

        <main id="top" className="flex flex-1 items-center justify-center px-6 py-10 sm:px-10">
          <div className="enter-up w-full max-w-[400px]">
            {eyebrow && (
              <div className="mb-3 inline-flex items-center gap-2 rounded-full border border-zinc-200 bg-surface px-3 py-1 font-mono text-[13px] font-medium text-ink">
                <span className="h-2 w-2 rounded-full bg-mint ring-1 ring-ink/20" aria-hidden="true" />
                <span>{eyebrow}</span>
              </div>
            )}

            <h1 className="text-[28px] font-medium leading-[1.18] tracking-[-0.028em] text-ink sm:text-[32px]">
              {title}
            </h1>
            {subtitle && (
              <p className="mt-2.5 text-[15px] leading-relaxed text-muted">{subtitle}</p>
            )}

            <div className="mt-7">{children}</div>

            {footerNote && (
              <p className="mt-7 border-t border-zinc-200 pt-5 text-[13px] leading-relaxed text-muted">
                {footerNote}
              </p>
            )}
          </div>
        </main>
      </div>
    </div>
  );
}

export function FormError({ message }: { message?: string | null }) {
  if (!message) return null;
  return (
    <div
      role="alert"
      className="flex items-start gap-2.5 rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm text-red-800"
    >
      <svg
        width="16"
        height="16"
        viewBox="0 0 16 16"
        fill="none"
        aria-hidden="true"
        className="mt-0.5 shrink-0 text-red-600"
      >
        <circle cx="8" cy="8" r="6.5" stroke="currentColor" strokeWidth="1.4" />
        <path d="M8 4.75V8.5" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
        <circle cx="8" cy="11.1" r="0.85" fill="currentColor" />
      </svg>
      <span>{message}</span>
    </div>
  );
}
