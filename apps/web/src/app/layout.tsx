import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "SkillRadar — Tech & Internship Market Intelligence",
  description:
    "Analisis tren skill magang dan entry-level teknologi di Indonesia berbasis data lowongan nyata.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="id">
      <body className="min-h-screen bg-white text-neutral-950 antialiased">
        {children}
      </body>
    </html>
  );
}
