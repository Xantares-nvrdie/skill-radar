import Link from "next/link";

export default function NotFound() {
  return (
    <main className="mx-auto flex min-h-screen max-w-md flex-col items-start justify-center gap-3 px-6">
      <h1 className="text-xl font-semibold">Halaman tidak ditemukan</h1>
      <p className="text-sm text-neutral-600">
        Rute yang kamu buka tidak tersedia.
      </p>
      <Link
        href="/"
        className="text-sm font-medium text-neutral-900 underline underline-offset-4"
      >
        Kembali ke beranda
      </Link>
    </main>
  );
}
