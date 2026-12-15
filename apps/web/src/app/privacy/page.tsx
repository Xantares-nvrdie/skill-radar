import type { Metadata } from "next";
import Link from "next/link";
import { SiteHeader } from "@/components/layout/SiteHeader";
import { SiteFooter } from "@/components/layout/SiteFooter";

export const metadata: Metadata = {
  title: "Kebijakan Privasi",
  description:
    "Informasi pengumpulan data, cookie sesi, dan hak penghapusan akun SkillRadar sesuai UU PDP No. 27 Tahun 2022.",
};

export default function PrivacyPage() {
  return (
    <>
      <SiteHeader />

      <main id="main-content" className="flex-1 bg-white px-4 py-14 sm:px-6">
        <div className="mx-auto max-w-[740px]">
          <p className="text-xs font-semibold uppercase tracking-wider text-[#0066cc]">
            Privasi & Keamanan
          </p>
          <h1
            className="apple-display mt-2 text-[#1d1d1f]"
            style={{ fontSize: "clamp(32px, 4vw, 48px)" }}
          >
            Kebijakan Privasi SkillRadar
          </h1>
          <p className="mt-3 text-base text-[#515154]">
            Disusun sesuai prinsip pelindungan data pribadi (UU No. 27 Tahun
            2022).
          </p>

          <div className="mt-10 space-y-6">
            <section className="apple-card-flat p-6">
              <h2 className="text-base font-semibold text-[#1d1d1f]">
                1. Data yang kami simpan
              </h2>
              <p className="mt-2 text-sm leading-relaxed text-[#515154]">
                Untuk pengguna tamu, kami tidak menyimpan data pribadi di
                server; daftar skill tamu hanya berada di{" "}
                <code className="rounded bg-white px-1.5 py-0.5 text-xs">
                  localStorage
                </code>{" "}
                browser kamu. Untuk akun terdaftar, kami hanya menyimpan email,
                nama lengkap, hash kata sandi (bcrypt), daftar skill tersimpan,
                bookmark role, dan riwayat snapshot Skill Gap Analyzer.
              </p>
            </section>

            <section className="apple-card-flat p-6">
              <h2 className="text-base font-semibold text-[#1d1d1f]">
                2. Penggunaan cookie
              </h2>
              <p className="mt-2 text-sm leading-relaxed text-[#515154]">
                SkillRadar tidak memakai cookie pelacakan pihak ketiga. Kami
                hanya menggunakan dua cookie sesi same-origin saat kamu login:{" "}
                <code className="rounded bg-white px-1.5 py-0.5 text-xs">
                  sr_refresh
                </code>{" "}
                (HttpOnly) dan{" "}
                <code className="rounded bg-white px-1.5 py-0.5 text-xs">
                  sr_session
                </code>{" "}
                (penanda sesi tanpa rahasia).
              </p>
            </section>

            <section className="apple-card-flat p-6">
              <h2 className="text-base font-semibold text-[#1d1d1f]">
                3. Hak penghapusan akun
              </h2>
              <p className="mt-2 text-sm leading-relaxed text-[#515154]">
                Kamu dapat mengubah nama, mengganti kata sandi, atau menghapus
                akun secara permanen kapan saja di{" "}
                <Link
                  href="/settings"
                  className="font-medium text-[#0066cc] hover:underline"
                >
                  Pengaturan Akun
                </Link>
                . Seluruh data pribadi akan langsung dihapus dari database.
              </p>
            </section>
          </div>
        </div>
      </main>

      <SiteFooter />
    </>
  );
}
