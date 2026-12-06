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

// Endpoint autentikasi yang tidak boleh memicu auto-refresh 401 maupun redirect otomatis ke /login.
const NO_REFRESH_PATHS = new Set([
  "/auth/login",
  "/auth/refresh",
  "/auth/logout",
  "/auth/activate",
  "/auth/2fa/verify",
]);

function shouldAutoRefresh(path: string): boolean {
  const clean = path.split("?")[0];
  return !NO_REFRESH_PATHS.has(clean);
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

async function raw(path: string, init: RequestInit, json = true): Promise<Response> {
  const headers: Record<string, string> = json ? { "Content-Type": "application/json" } : {};
  return fetch(`/api/v1${path}`, {
    ...init,
    credentials: "same-origin",
    headers: { ...headers, ...(init.headers as Record<string, string> | undefined) },
  });
}

async function handleJsonResponse<T>(path: string, res: Response): Promise<{ data: T; meta: Meta }> {
  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    const e = json?.error ?? {};
    if (res.status === 401 && shouldAutoRefresh(path) && typeof window !== "undefined") {
      window.location.href = "/login";
    }
    throw new ApiError(res.status, e.code ?? "ERROR", e.message ?? "Terjadi kesalahan.", e.details ?? []);
  }
  return { data: json.data as T, meta: json.meta ?? {} };
}

export async function api<T = unknown>(
  path: string,
  opts: { method?: string; body?: unknown; signal?: AbortSignal } = {},
): Promise<{ data: T; meta: Meta }> {
  const init: RequestInit = {
    method: opts.method ?? "GET",
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    signal: opts.signal,
  };
  let res = await raw(path, init, true);
  if (res.status === 401 && shouldAutoRefresh(path)) {
    if (await refreshSession()) res = await raw(path, init, true);
  }
  return handleJsonResponse<T>(path, res);
}

/** Upload multipart/form-data dengan auto-refresh sesi 401. */
export async function apiForm<T = unknown>(
  path: string,
  body: FormData,
  opts: { method?: string } = {},
): Promise<{ data: T; meta: Meta }> {
  const init: RequestInit = { method: opts.method ?? "POST", body };
  let res = await raw(path, init, false);
  if (res.status === 401 && shouldAutoRefresh(path)) {
    if (await refreshSession()) res = await raw(path, init, false);
  }
  return handleJsonResponse<T>(path, res);
}

/** Unduh file biner (Excel/PDF/template) melalui BFF dengan auto-refresh sesi 401. */
export async function apiDownload(path: string, fallbackFilename: string): Promise<void> {
  const init: RequestInit = { method: "GET" };
  let res = await raw(path, init, false);
  if (res.status === 401 && shouldAutoRefresh(path)) {
    if (await refreshSession()) res = await raw(path, init, false);
  }
  if (!res.ok) {
    await handleJsonResponse(path, res);
    return;
  }
  const cd = res.headers.get("Content-Disposition") ?? "";
  const starMatch = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(cd);
  const plainMatch = /filename="?([^";]+)"?/i.exec(cd);
  let filename = fallbackFilename;
  if (starMatch?.[1]) {
    try {
      filename = decodeURIComponent(starMatch[1]);
    } catch {
      filename = starMatch[1];
    }
  } else if (plainMatch?.[1]) {
    filename = plainMatch[1];
  }
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

export async function logout() {
  await fetch("/api/v1/auth/logout", { method: "POST", credentials: "same-origin" }).catch(() => {});
  window.location.href = "/login";
}

// ---------- tipe ----------
export type Scope = "ALL" | "DEPARTMENT" | "DIRECT_REPORTS" | "SELF" | "LIMITED" | "NONE";

export interface Me {
  id: string;
  employee_id?: string | null;
  email: string;
  full_name: string;
  role: { id: string; code: string; name: string };
  stage: "full" | "setup_2fa" | "pending_2fa";
  totp_enabled: boolean;
  requires_2fa: boolean;
  has_approval_inbox?: boolean;
  pending_approvals_count?: number;
  permissions: { code: string; scope: Scope }[];
}
