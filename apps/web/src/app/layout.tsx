import type { Metadata } from "next";
import { headers } from "next/headers";
import { Inter } from "next/font/google";
import { AppProviders } from "@/components/providers/AppProviders";
import "./globals.css";

const inter = Inter({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-inter",
  display: "swap",
});

export const metadata: Metadata = {
  title: {
    default: "SkillRadar: Peta Skill Magang & Kerja Teknologi Indonesia",
    template: "%s | SkillRadar",
  },
  description:
    "Analisis permintaan skill teknologi dan magang di Indonesia berbasis data lowongan nyata 90 hari terakhir, lengkap dengan Skill Gap Analyzer dan Perbandingan Role.",
};

export default async function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  // Reading headers() opts into dynamic rendering so Next.js stamps the per-request x-nonce onto framework scripts.
  await headers();

  return (
    <html lang="id" className={inter.variable}>
      <body className="flex min-h-screen flex-col bg-white text-[#1d1d1f]">
        <a href="#main-content" className="sr-skip-link">
          Lewati ke konten utama
        </a>
        <AppProviders>{children}</AppProviders>
      </body>
    </html>
  );
}
