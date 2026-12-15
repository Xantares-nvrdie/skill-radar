import type { Metadata } from "next";
import { Suspense } from "react";
import { LoginClient } from "@/features/auth/LoginClient";

export const metadata: Metadata = {
  title: "Masuk",
  robots: { index: false, follow: false },
};

export default function LoginPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-white text-sm text-[#525763]">
          Memuat halaman masuk...
        </div>
      }
    >
      <LoginClient />
    </Suspense>
  );
}
