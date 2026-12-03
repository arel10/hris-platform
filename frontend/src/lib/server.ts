import "server-only";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import type { Me } from "./api";

export const BACKEND_URL = process.env.BACKEND_URL ?? "http://localhost:8080";

export async function getMe(): Promise<Me | null> {
  const jar = await cookies();
  const access = jar.get("hris_access")?.value;
  if (!access) return null;
  try {
    const res = await fetch(`${BACKEND_URL}/api/v1/auth/me`, {
      headers: { Cookie: `hris_access=${access}` },
      cache: "no-store",
    });
    if (!res.ok) return null;
    return (await res.json()).data as Me;
  } catch {
    return null;
  }
}

/** Untuk halaman terproteksi: pastikan login penuh dan memiliki permission (opsional). */
export async function requireMe(permission?: string): Promise<Me> {
  const me = await getMe();
  if (!me) redirect("/login");
  if (me.stage === "setup_2fa") redirect("/setup-2fa");
  if (me.stage !== "full") redirect("/login");
  if (permission && !me.permissions.some((p) => p.code === permission)) redirect("/forbidden");
  return me;
}
