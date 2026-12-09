import { NextRequest, NextResponse } from "next/server";

const BACKEND_URL = (process.env.BACKEND_URL ?? "http://localhost:8080").trim().replace(/\/+$/, "");
const PUBLIC_PATHS = ["/login", "/activate"];
const TOKEN_CHAR_RE = /^[\w.-]+$/;

interface RefreshOutcome {
  ok: boolean;
  setCookies: string[];
}

// Single-flight in-memory per refresh token agar prefetch/tab paralel setelah cookie hris_access kedaluwarsa
// tidak memicu rotasi ganda yang dibaca backend sebagai REFRESH_TOKEN_REUSE_DETECTED.
const inflightRefresh = new Map<string, Promise<RefreshOutcome>>();

function refreshOnce(refreshToken: string, origin: string, userAgent: string): Promise<RefreshOutcome> {
  const existing = inflightRefresh.get(refreshToken);
  if (existing) return existing;

  const p = fetch(`${BACKEND_URL}/api/v1/auth/refresh`, {
    method: "POST",
    headers: {
      Cookie: `hris_refresh=${refreshToken}`,
      Origin: origin,
      "User-Agent": userAgent,
    },
    cache: "no-store",
  })
    .then((res) => ({ ok: res.ok, setCookies: res.headers.getSetCookie() }))
    .finally(() => {
      // Pertahankan hasil selama jendela singkat untuk menyatukan request paralel yang tiba hampir bersamaan.
      setTimeout(() => inflightRefresh.delete(refreshToken), 1500);
    });

  inflightRefresh.set(refreshToken, p);
  return p;
}

/**
 * Access token hanya berumur 15 menit sehingga cookie-nya hilang saat kedaluwarsa. Bila refresh token
 * masih ada, rotasi sesi di sini (BFF) dengan single-flight dan teruskan cookie baru ke server component maupun browser.
 */
export async function proxy(req: NextRequest) {
  const { pathname } = req.nextUrl;
  const isPublic = PUBLIC_PATHS.some((p) => pathname === p || pathname.startsWith(p + "/"));
  const isActivate = pathname === "/activate" || pathname.startsWith("/activate/");
  const hasAccess = req.cookies.has("hris_access");
  const refresh = req.cookies.get("hris_refresh")?.value;

  if (!hasAccess && refresh && !isActivate && TOKEN_CHAR_RE.test(refresh)) {
    try {
      const { ok, setCookies } = await refreshOnce(
        refresh,
        req.nextUrl.origin,
        req.headers.get("user-agent") ?? "",
      );
      if (ok && setCookies.length) {
        const fwd = new Headers(req.headers);
        const pairs = new Map<string, string>();
        req.cookies.getAll().forEach((c) => pairs.set(c.name, c.value));
        for (const sc of setCookies) {
          const segments = sc.split(";").map((s) => s.trim());
          const nv = segments[0] ?? "";
          const i = nv.indexOf("=");
          if (i <= 0) continue;
          const name = nv.slice(0, i);
          const val = nv.slice(i + 1);
          const expired = segments.some((seg) => /^max-age\s*=\s*(?:-?\d+)$/i.test(seg) && Number(seg.split("=")[1]) <= 0);
          if (expired || val === "") {
            pairs.delete(name);
          } else {
            pairs.set(name, val);
          }
        }
        fwd.set("cookie", [...pairs].map(([k, v]) => `${k}=${v}`).join("; "));
        const out = NextResponse.next({ request: { headers: fwd } });
        setCookies.forEach((sc) => out.headers.append("set-cookie", sc));
        return out;
      }
      // Refresh gagal: bersihkan cookie sisa
      const out = isPublic ? NextResponse.next() : NextResponse.redirect(new URL("/login", req.url));
      setCookies.forEach((sc) => out.headers.append("set-cookie", sc));
      return out;
    } catch {
      /* backend tidak tersedia: lanjutkan, halaman akan mengarahkan ke login */
    }
  }

  if (!isPublic && !hasAccess && !refresh) {
    return NextResponse.redirect(new URL("/login", req.url));
  }
  return NextResponse.next();
}

export const config = {
  matcher: [
    {
      source: "/((?!api/|_next/|favicon\\.ico$|icon\\.png$|ranah-logo\\.png$|manifest\\.webmanifest$|forbidden(?:/|$)).*)",
      missing: [
        { type: "header", key: "next-router-prefetch" },
        { type: "header", key: "purpose", value: "prefetch" },
      ],
    },
  ],
};
