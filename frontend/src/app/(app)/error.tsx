"use client";

import Link from "next/link";
import { useEffect } from "react";
import { Alert } from "@/components/ui";

export default function AppSegmentError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    // Log digest only to avoid dumping stack traces to end users.
    console.error("App segment error:", error.digest ?? error.name);
  }, [error]);

  return (
    <div className="mx-auto max-w-xl space-y-5 py-10">
      <Alert tone="danger" title="Terjadi kendala saat memuat halaman">
        Halaman gagal ditampilkan karena gangguan sementara. Anda dapat mencoba memuat ulang halaman ini atau kembali
        ke beranda.
      </Alert>
      <div className="flex flex-wrap items-center gap-2.5">
        <button type="button" className="btn-primary btn-sm" onClick={() => reset()}>
          Coba lagi
        </button>
        <Link href="/dashboard" className="btn-secondary btn-sm">
          Kembali ke beranda
        </Link>
      </div>
    </div>
  );
}
