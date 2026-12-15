"use client";

export default function GlobalError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <main className="flex min-h-[calc(100vh-48px)] flex-col items-center justify-center bg-[#ffffff] px-6 text-center">
      <p className="text-[12px] font-semibold tracking-[0.06em] uppercase text-[#6e6e73]">
        Error
      </p>
      <h1 className="apple-display mt-2 text-[32px] font-semibold text-[#1d1d1f] sm:text-[44px]">
        Terjadi kesalahan.
      </h1>
      <p className="mt-3 max-w-md text-[17px] leading-[1.47] text-[#515154]">
        Permintaan gagal diproses. Coba muat ulang halaman.
      </p>
      <button
        type="button"
        onClick={() => reset()}
        className="apple-pill-primary mt-6"
      >
        Coba lagi
      </button>
    </main>
  );
}
