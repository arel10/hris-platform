import Link from "next/link";
import { BrandMark } from "@/components/auth-shell";
import { IconArrowLeft, IconShield } from "@/components/icons";

export default function Forbidden() {
  return (
    <main className="grid min-h-screen place-items-center bg-canvas p-6">
      <div className="enter-up w-full max-w-md">
        <div className="mb-6 flex items-center justify-center gap-3">
          <BrandMark />
          <div>
            <p className="text-[16px] font-semibold leading-tight tracking-[-0.02em] text-ink">Ranah</p>
            <p className="text-[11px] text-muted">Sistem Manajemen SDM</p>
          </div>
        </div>

        <div className="card p-7 text-center sm:p-8">
          <span className="mx-auto grid h-14 w-14 place-items-center rounded-2xl border border-red-200 bg-red-50 text-red-600">
            <IconShield size={26} />
          </span>
          <p className="mt-5 text-xs font-semibold tracking-wide text-red-600">HTTP 403</p>
          <h1 className="mt-1 text-xl font-semibold tracking-tight text-ink">Akses ditolak</h1>
          <p className="mx-auto mt-2 max-w-xs text-[13.5px] leading-relaxed text-muted">
            Anda tidak memiliki izin untuk membuka halaman ini. Hubungi administrator bila Anda merasa ini sebuah kekeliruan.
          </p>
          <div className="mt-6 flex flex-col gap-2.5">
            <Link href="/dashboard" className="btn-primary w-full">
              <IconArrowLeft size={15} />
              Kembali ke beranda
            </Link>
            <Link href="/login" className="btn-secondary w-full">
              Masuk dengan akun lain
            </Link>
          </div>
        </div>

        <p className="mt-5 text-center text-xs text-faint">
          Permintaan akses ini tercatat pada Audit Log Ranah.
        </p>
      </div>
    </main>
  );
}
