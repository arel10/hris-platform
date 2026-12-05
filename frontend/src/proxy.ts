import { NextRequest, NextResponse } from "next/server";

const BACKEND_URL = process.env.BACKEND_URL ?? "http://localhost:8080";
const PUBLIC_PATHS = ["/login", "/activate"];

/**
 * Access token hanya berumur 15 menit sehingga cookie-nya hilang saat kedaluwarsa. Bila refresh token
 * masih ada, rotasi sesi di sini (BFF) dan teruskan cookie baru ke server component maupun browser.
 */
export async function proxy(req: NextRequest) {
  const { pathname } = req.nextUrl;
  const isPublic = PUBLIC_PATHS.some((p) => pathname === p || pathname.startsWith(p + "/"));
  const hasAccess = req.cookies.has("hris_access");
  const refresh = req.cookies.get("hris_refresh")?.value;

  if (!hasAccess && refresh) {
    try {
      const res = await fetch(`${BACKEND_URL}/api/v1/auth/refresh`, {
        method: "POST",
        headers: {
          Cookie: `hris_refresh=${refresh}`,
          "X-Forwarded-For": req.headers.get("x-forwarded-for") ?? "",
          "User-Agent": req.headers.get("user-agent") ?? "",
        },
        cache: "no-store",
      });
      const setCookies = res.headers.getSetCookie();
      if (res.ok && setCookies.length) {
        const fwd = new Headers(req.headers);
        const pairs = new Map<string, string>();
        req.cookies.getAll().forEach((c) => pairs.set(c.name, c.value));
        for (const sc of setCookies) {
          const [nv] = sc.split(";");
          const i = nv.indexOf("=");
          pairs.set(nv.slice(0, i), nv.slice(i + 1));
        }
        fwd.set("cookie", [...pairs].map(([k, v]) => `${k}=${v}`).join("; "));
        const out = NextResponse.next({ request: { headers: fwd } });
        setCookies.forEach((sc) => out.headers.append("set-cookie", sc));
        return out;
      }
      // refresh gagal: bersihkan cookie sisa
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
  matcher: ["/((?!api/|_next/|favicon\\.ico|icon\\.png|ranah-logo\\.png|forbidden|.*\\.(?:png|jpg|jpeg|svg|webp|ico)$).*)"],
};
