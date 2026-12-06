/**
 * Mengembalikan tanggal lokal perangkat dalam format YYYY-MM-DD (menghindari bug UTC 00:00–07:00 WIB dari toISOString).
 */
export function localDateISO(daysAgo = 0): string {
  const d = new Date();
  if (daysAgo !== 0) d.setDate(d.getDate() - daysAgo);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

const MONTHS_ID_SHORT = ["", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];

/** Memformat YYYY-MM-DD (atau ISO timestamp) menjadi "25 Des 2026" sesuai UI/UX Spec §4.2. */
export function formatDateID(iso?: string | null): string {
  if (!iso) return "—";
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso.trim());
  if (m) {
    const mon = Number(m[2]);
    if (mon >= 1 && mon <= 12) {
      return `${Number(m[3])} ${MONTHS_ID_SHORT[mon]} ${m[1]}`;
    }
  }
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("id-ID", {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "Asia/Jakarta",
  }).format(d);
}

/** Memformat ISO timestamp menjadi "24 Des 2026, 14:20 WIB". */
export function formatDateTimeWIB(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const formatted = new Intl.DateTimeFormat("id-ID", {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
    timeZone: "Asia/Jakarta",
  }).format(d);
  return `${formatted} WIB`;
}

/** Memformat ISO timestamp menjadi "08:15 WIB". */
export function formatTimeWIB(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const formatted = new Intl.DateTimeFormat("id-ID", {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
    timeZone: "Asia/Jakarta",
  }).format(d);
  return `${formatted} WIB`;
}

/** Daftar tahun historis (retensi 10 tahun sesuai UU PDP + 1 tahun ke depan). */
export function historicalYears(pastYears = 9): number[] {
  const cur = new Date().getFullYear();
  const out: number[] = [cur + 1];
  for (let i = 0; i <= pastYears; i++) {
    out.push(cur - i);
  }
  return out;
}
