"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { z } from "zod";
import {
  apiClient,
  extractErrorMessage,
  reconcileGuestSkillsAfterAuth,
} from "@/lib/api-client";
import { useAuthStore } from "@/features/auth/store";
import { SiteHeader } from "@/components/layout/SiteHeader";
import { SiteFooter } from "@/components/layout/SiteFooter";

const loginSchema = z.object({
  email: z.string().trim().email("Masukkan alamat email yang valid."),
  password: z.string().min(1, "Kata sandi wajib diisi."),
});

function safeNextPath(raw: string | null): string {
  if (!raw || !raw.startsWith("/") || raw.startsWith("//")) return "/";
  return raw;
}

export function LoginClient() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const setSession = useAuthStore((s) => s.setSession);

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrorMsg(null);

    const parsed = loginSchema.safeParse({ email, password });
    if (!parsed.success) {
      setErrorMsg(
        parsed.error.issues[0]?.message ?? "Periksa kembali input kamu.",
      );
      return;
    }

    setSubmitting(true);
    try {
      const { data, error } = await apiClient.POST("/auth/login", {
        body: parsed.data,
      });
      if (error || !data) {
        setErrorMsg(extractErrorMessage(error, "Email atau kata sandi salah."));
        return;
      }

      setSession(data.data.access_token, data.data.user);
      await reconcileGuestSkillsAfterAuth();
      router.push(safeNextPath(searchParams.get("next")));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <SiteHeader />

      <main
        id="main-content"
        className="flex flex-1 items-center justify-center bg-[#f5f5f7] px-4 py-14 sm:px-6"
      >
        <div className="apple-card w-full max-w-[440px] p-7 sm:p-9">
          <h1 className="apple-display text-3xl text-[#1d1d1f]">
            Masuk ke SkillRadar.
          </h1>
          <p className="mt-2 text-sm text-[#515154]">
            Akses profil skill tersimpan, bookmark role, dan riwayat analisis
            kamu.
          </p>

          <form onSubmit={handleSubmit} className="mt-7 space-y-4" noValidate>
            <div>
              <label
                htmlFor="login-email"
                className="mb-1.5 block text-xs font-medium text-[#515154]"
              >
                Email
              </label>
              <input
                id="login-email"
                type="email"
                autoComplete="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="email@example.com"
                className="apple-input"
              />
            </div>

            <div>
              <label
                htmlFor="login-password"
                className="mb-1.5 block text-xs font-medium text-[#515154]"
              >
                Kata sandi
              </label>
              <input
                id="login-password"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Masukkan kata sandi"
                className="apple-input"
              />
            </div>

            {errorMsg && (
              <p
                role="alert"
                className="rounded-xl border border-[#c92a2a]/30 bg-[#fff5f5] px-4 py-2.5 text-sm text-[#c92a2a]"
              >
                {errorMsg}
              </p>
            )}

            <button
              type="submit"
              disabled={submitting}
              className="apple-pill-primary mt-2 w-full"
            >
              {submitting ? "Memproses..." : "Masuk"}
            </button>
          </form>

          <p className="mt-6 text-center text-sm text-[#515154]">
            Belum punya akun?{" "}
            <Link
              href="/register"
              className="font-medium text-[#0066cc] hover:underline"
            >
              Buat akun baru
            </Link>
          </p>
        </div>
      </main>

      <SiteFooter />
    </>
  );
}
