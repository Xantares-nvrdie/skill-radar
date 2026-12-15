import Link from "next/link";

export default function NotFound() {
  return (
    <main className="flex min-h-[calc(100vh-48px)] flex-col items-center justify-center bg-[#ffffff] px-6 text-center">
      <p className="text-[12px] font-semibold tracking-[0.06em] uppercase text-[#6e6e73]">
        404
      </p>
      <h1 className="apple-display mt-2 text-[32px] font-semibold text-[#1d1d1f] sm:text-[44px]">
        Halaman tidak ditemukan.
      </h1>
      <p className="mt-3 max-w-md text-[17px] leading-[1.47] text-[#515154]">
        Rute yang kamu buka tidak tersedia atau sudah dipindahkan.
      </p>
      <Link href="/" className="apple-pill-primary mt-6">
        Kembali ke beranda
      </Link>
    </main>
  );
}
