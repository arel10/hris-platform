"use client";

export default function GlobalError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <html lang="id">
      <body className="flex min-h-screen items-center justify-center bg-[#fafafa] px-5 text-[#09090b] antialiased">
        <div className="w-full max-w-md rounded-2xl border border-[#e4e4e7] bg-white p-7 text-center shadow-sm">
          <p className="text-xs font-semibold uppercase tracking-widest text-[#71717a]">Ranah</p>
          <h1 className="mt-2 text-lg font-semibold">Terjadi kesalahan tak terduga</h1>
          <p className="mt-2 text-sm leading-relaxed text-[#52525b]">
            Sesi antarmuka mengalami gangguan sementara. Silakan muat ulang halaman untuk melanjutkan.
          </p>
          <button
            type="button"
            onClick={() => reset()}
            className="mt-5 inline-flex h-10 items-center justify-center rounded-xl bg-[#09090b] px-4 text-sm font-medium text-white hover:bg-[#18181b]"
          >
            Muat ulang
          </button>
        </div>
      </body>
    </html>
  );
}
