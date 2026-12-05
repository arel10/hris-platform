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
