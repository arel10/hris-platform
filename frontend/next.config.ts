import type { NextConfig } from "next";

const backend = (process.env.BACKEND_URL ?? "http://localhost:8080").trim().replace(/\/+$/, "");
const s3Origin = (process.env.NEXT_PUBLIC_S3_ORIGIN ?? "").trim().replace(/\/+$/, "");

const isProd = process.env.NODE_ENV === "production";

const imgSources = [
  "'self'",
  "data:",
  "blob:",
  "https://server.arcgisonline.com",
  ...(s3Origin.startsWith("https://") || (!isProd && s3Origin.startsWith("http://")) ? [s3Origin] : []),
].join(" ");

const nextConfig: NextConfig = {
  output: "standalone",
  poweredByHeader: false,
  // BFF: browser hanya berbicara ke origin frontend; cookie HttpOnly diteruskan ke API Go.
  async rewrites() {
    return [{ source: "/api/v1/:path*", destination: `${backend}/api/v1/:path*` }];
  },
  async headers() {
    const securityHeaders = [
      { key: "X-Content-Type-Options", value: "nosniff" },
      { key: "X-Frame-Options", value: "DENY" },
      { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
      { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(self)" },
      {
        key: "Content-Security-Policy",
        value: [
          "default-src 'self'",
          "script-src 'self' 'unsafe-inline'" + (isProd ? "" : " 'unsafe-eval'"),
          "style-src 'self' 'unsafe-inline'",
          `img-src ${imgSources}`,
          "connect-src 'self' https://nominatim.openstreetmap.org",
          "object-src 'none'",
          "frame-ancestors 'none'",
          "form-action 'self'",
          "base-uri 'self'",
        ].join("; "),
      },
    ];
    if (isProd) {
      securityHeaders.push({
        key: "Strict-Transport-Security",
        value: "max-age=63072000; includeSubDomains",
      });
    }
    return [{ source: "/:path*", headers: securityHeaders }];
  },
};

export default nextConfig;
