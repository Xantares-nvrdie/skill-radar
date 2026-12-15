import type { Metadata } from "next";
import { Suspense } from "react";
import { AnalyzerClient } from "@/features/analyzer/AnalyzerClient";

export const metadata: Metadata = {
  title: "Skill Gap Analyzer",
  description:
    "Hitung Weighted Match Score dan temukan skill prioritas untuk role teknologi incaranmu.",
};

export default function AnalyzerPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-white text-sm text-[#525763]">
          Memuat Skill Gap Analyzer...
        </div>
      }
    >
      <AnalyzerClient />
    </Suspense>
  );
}
