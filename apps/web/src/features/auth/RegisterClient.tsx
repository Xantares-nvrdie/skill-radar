"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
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

const registerSchema = z.object({
  full_name: z
    .string()
    .trim()
    .min(1, "Nama lengkap wajib diisi.")
    .max(120, "Nama maksimal 120 karakter."),
  email: z
    .string()
    .trim()
    .email("Masukkan alamat email yang valid.")
    .max(254, "Email maksimal 254 karakter."),
  password: z
    .string()
    .refine((v) => new TextEncoder().encode(v).length >= 8, {
      message: "Kata sandi minimal 8 karakter.",
    })
    .refine((v) => new TextEncoder().encode(v).length <= 72, {
      message: "Kata sandi maksimal 72 byte.",
    })
    .refine((v) => v.trim().length > 0, {
      message: "Kata sandi tidak boleh hanya berisi spasi.",
    }),
});

export function RegisterClient() {
  const router = useRouter();
  const setSession = useAuthStore((s) => s.setSession);

  const [fullName, setFullName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrorMsg(null);

    const parsed = registerSchema.safeParse({
      full_name: fullName,
      email,
      password,
    });
    if (!parsed.success) {
      setErrorMsg(
        parsed.error.issues[0]?.message ?? "Periksa kembali input kamu.",
      );
      return;
    }

    setSubmitting(true);
    try {
      const { data, error } = await apiClient.POST("/auth/register", {
        body: parsed.data,
      });
      if (error || !data) {
        setErrorMsg(extractErrorMessage(error, "Pendaftaran gagal."));
        return;
      }

      setSession(data.data.access_token, data.data.user);
      await reconcileGuestSkillsAfterAuth();
      router.push("/profile");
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
        <div className="apple-card w-full max-w-[460px] p-7 sm:p-9">
          <h1 className="apple-display text-3xl text-[#1d1d1f]">
            Buat Akun SkillRadar.
          </h1>
          <p className="mt-2 text-sm text-[#515154]">
            Simpan daftar skill kamu, tandai role incaran, dan pantau progres
            Match Score.
          </p>

          <div
            role="note"
            className="mt-5 rounded-2xl border border-[#e6c373] bg-[#fff9eb] px-4 py-3 text-xs leading-relaxed text-[#6b4400]"
          >
            Catatan: fitur reset kata sandi belum tersedia di versi MVP. Simpan
            kata sandi kamu di pengelola sandi dengan aman.
          </div>

          <form onSubmit={handleSubmit} className="mt-6 space-y-4" noValidate>
            <div>
              <label
                htmlFor="reg-name"
                className="mb-1.5 block text-xs font-medium text-[#515154]"
              >
                Nama lengkap
              </label>
              <input
                id="reg-name"
                type="text"
                autoComplete="name"
                required
                value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                placeholder="Nama Lengkap"
                className="apple-input"
              />
            </div>

            <div>
              <label
                htmlFor="reg-email"
                className="mb-1.5 block text-xs font-medium text-[#515154]"
              >
                Email
              </label>
              <input
                id="reg-email"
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
                htmlFor="reg-password"
                className="mb-1.5 block text-xs font-medium text-[#515154]"
              >
                Kata sandi (8 sampai 72 karakter)
              </label>
              <input
                id="reg-password"
                type="password"
                autoComplete="new-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Minimal 8 karakter"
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
              {submitting ? "Mendaftarkan..." : "Buat Akun"}
            </button>
          </form>

          <p className="mt-6 text-center text-sm text-[#515154]">
            Sudah punya akun?{" "}
            <Link
              href="/login"
              className="font-medium text-[#0066cc] hover:underline"
            >
              Masuk di sini
            </Link>
          </p>
        </div>
      </main>

      <SiteFooter />
    </>
  );
}
