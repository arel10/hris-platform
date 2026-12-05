import Link from "next/link";
import { BrandMark } from "@/components/auth-shell";

export default function NotFound() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-canvas px-5 py-12">
      <div className="card w-full max-w-md p-7 text-center">
        <div className="mb-4 flex justify-center">
          <BrandMark />
        </div>
        <p className="text-xs font-semibold uppercase tracking-widest text-muted">404</p>
        <h1 className="mt-1.5 text-xl font-semibold tracking-tight text-ink">Halaman tidak ditemukan</h1>
        <p className="mt-2 text-[13.5px] leading-relaxed text-muted">
          Tautan yang Anda buka mungkin sudah dipindahkan atau tidak tersedia di Ranah.
        </p>
        <div className="mt-6 flex flex-wrap items-center justify-center gap-2.5">
          <Link href="/dashboard" className="btn-primary btn-sm">
            Kembali ke beranda
          </Link>
          <Link href="/login" className="btn-secondary btn-sm">
            Halaman masuk
          </Link>
        </div>
      </div>
    </div>
  );
}
