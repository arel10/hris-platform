// Lapisan akses API sisi browser. Cookie HttpOnly dikirim otomatis (same-origin via rewrite Next.js).

export type Meta = Record<string, unknown> & { request_id?: string };

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details: { field: string; issue: string }[] = [],
  ) {
    super(message);
  }
}

let refreshing: Promise<boolean> | null = null;

// single-flight agar dua request paralel tidak memicu rotasi refresh token ganda (dianggap token reuse).
function refreshSession(): Promise<boolean> {
  refreshing ??= fetch("/api/v1/auth/refresh", { method: "POST", credentials: "same-origin" })
    .then((r) => r.ok)
    .catch(() => false)
    .finally(() => {
      setTimeout(() => (refreshing = null), 0);
    });
  return refreshing;
}

async function raw(path: string, init: RequestInit): Promise<Response> {
  return fetch(`/api/v1${path}`, {
    ...init,
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", ...(init.headers ?? {}) },
  });
}

export async function api<T = unknown>(
  path: string,
  opts: { method?: string; body?: unknown } = {},
): Promise<{ data: T; meta: Meta }> {
  const init: RequestInit = {
    method: opts.method ?? "GET",
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
  };
  let res = await raw(path, init);
  if (res.status === 401 && !path.startsWith("/auth/")) {
    if (await refreshSession()) res = await raw(path, init);
  }
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const e = json?.error ?? {};
    if (res.status === 401 && !path.startsWith("/auth/") && typeof window !== "undefined") {
      window.location.href = "/login";
    }
    throw new ApiError(res.status, e.code ?? "ERROR", e.message ?? "Terjadi kesalahan.", e.details ?? []);
  }
  return { data: json.data as T, meta: json.meta ?? {} };
}

export async function logout() {
  await fetch("/api/v1/auth/logout", { method: "POST", credentials: "same-origin" }).catch(() => {});
  window.location.href = "/login";
}

// ---------- tipe ----------
export type Scope = "ALL" | "DEPARTMENT" | "DIRECT_REPORTS" | "SELF" | "LIMITED" | "NONE";

export interface Me {
  id: string;
  email: string;
  full_name: string;
  role: { id: string; code: string; name: string };
  stage: "full" | "setup_2fa" | "pending_2fa";
  totp_enabled: boolean;
  requires_2fa: boolean;
  permissions: { code: string; scope: Scope }[];
}
