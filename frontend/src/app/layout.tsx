import "./globals.css";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "HRIS Platform",
  description: "Sistem manajemen SDM internal perusahaan",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="id">
      <body>{children}</body>
    </html>
  );
}
