import type { Metadata } from "next";
import { Suspense } from "react";
import { CompareClient } from "@/features/compare/CompareClient";

export const metadata: Metadata = {
  title: "Role Comparison Matrix",
  description:
    "Bandingkan Top 20 skill antara dua role teknologi di Indonesia secara berdampingan.",
};

export default function ComparePage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-white text-sm text-[#525763]">
          Memuat Role Comparison Matrix...
        </div>
      }
    >
      <CompareClient />
    </Suspense>
  );
}
