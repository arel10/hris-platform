import Link from "next/link";

export default function Forbidden() {
  return (
    <main className="grid min-h-screen place-items-center p-6">
      <div className="card max-w-md p-8 text-center">
        <h1 className="text-xl font-semibold">Akses ditolak</h1>
        <p className="mt-2 text-sm text-zinc-600">Anda tidak memiliki izin untuk membuka halaman ini.</p>
        <Link href="/dashboard" className="btn-primary mt-6">Kembali ke dashboard</Link>
      </div>
    </main>
  );
}
