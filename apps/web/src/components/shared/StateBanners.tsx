"use client";

import { useEffect, useState } from "react";

export function formatJakartaDate(iso: string | undefined): string {
  if (!iso) return "-";
  try {
    return new Intl.DateTimeFormat("id-ID", {
      dateStyle: "medium",
      timeStyle: "short",
      timeZone: "Asia/Jakarta",
    }).format(new Date(iso));
  } catch {
    return iso;
  }
}

export function LowSampleBanner({ count }: { count: number }) {
  return (
    <div
      role="status"
      className="rounded-2xl border border-[#e6c373] bg-[#fff9eb] px-4 py-3 text-sm text-[#6b4400]"
    >
      <strong>Sampel rendah ({count} lowongan):</strong> jumlah data pada filter
      ini masih di bawah 10 lowongan, sehingga persentase bisa berubah saat data
      bertambah.
    </div>
  );
}

export function StaleDataBanner({ dataAsOf }: { dataAsOf: string }) {
  return (
    <div
      role="status"
      className="rounded-2xl border border-[#d2d2d7] bg-[#f5f5f7] px-4 py-3 text-sm text-[#1d1d1f]"
    >
      Data terakhir diperbarui <strong>{formatJakartaDate(dataAsOf)} WIB</strong>{" "}
      (lebih dari 10 hari lalu).
    </div>
  );
}

export function ColdStartNotice({ isLoading }: { isLoading: boolean }) {
  const [slow, setSlow] = useState(false);

  useEffect(() => {
    if (!isLoading) return;
    const timer = window.setTimeout(() => setSlow(true), 5000);
    return () => {
      window.clearTimeout(timer);
      setSlow(false);
    };
  }, [isLoading]);

  if (!isLoading || !slow) return null;

  return (
    <div
      role="status"
      className="rounded-2xl border border-[#0071e3]/30 bg-[#eef5ff] px-4 py-3 text-sm text-[#1d1d1f]"
    >
      Server sedang dinyalakan dari mode hemat daya. Mohon tunggu beberapa detik.
    </div>
  );
}

export function EmptyState({
  title,
  description,
  actionLabel,
  onAction,
}: {
  title: string;
  description: string;
  actionLabel?: string;
  onAction?: () => void;
}) {
  return (
    <div className="rounded-[20px] bg-[#f5f5f7] p-8 text-center">
      <h3 className="text-xl font-semibold tracking-[-0.02em] text-[#1d1d1f]">
        {title}
      </h3>
      <p className="mx-auto mt-2 max-w-md text-sm text-[#515154]">
        {description}
      </p>
      {actionLabel && onAction && (
        <button
          type="button"
          onClick={onAction}
          className="apple-pill-outline mt-5"
        >
          {actionLabel}
        </button>
      )}
    </div>
  );
}

export function ErrorFallback({
  message,
  onRetry,
}: {
  message: string;
  onRetry?: () => void;
}) {
  return (
    <div
      role="alert"
      className="rounded-[20px] border border-[#c92a2a]/30 bg-[#fff5f5] p-6 text-left"
    >
      <h3 className="text-base font-semibold text-[#c92a2a]">
        Gagal memuat data
      </h3>
      <p className="mt-1 text-sm text-[#1d1d1f]">{message}</p>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="apple-pill-subtle mt-4"
        >
          Muat ulang data
        </button>
      )}
    </div>
  );
}
