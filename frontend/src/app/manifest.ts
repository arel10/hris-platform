import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "Ranah — Sistem Manajemen SDM",
    short_name: "Ranah",
    description: "Ruang kerja terpadu untuk pengelolaan SDM, kehadiran GPS, lembur, cuti, dan penggajian.",
    start_url: "/attendance",
    display: "standalone",
    orientation: "portrait",
    background_color: "#f9fafb",
    theme_color: "#18181b",
    lang: "id",
    icons: [
      {
        src: "/icon.png",
        sizes: "512x512",
        type: "image/png",
        purpose: "any",
      },
      {
        src: "/ranah-logo.png",
        sizes: "512x512",
        type: "image/png",
        purpose: "maskable",
      },
    ],
  };
}
