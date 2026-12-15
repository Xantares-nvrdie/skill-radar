"use client";

import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient, extractErrorMessage } from "@/lib/api-client";
import {
  EmptyState,
  ErrorFallback,
  formatJakartaDate,
} from "@/components/shared/StateBanners";

export default function BookmarksPage() {
  const queryClient = useQueryClient();

  const bookmarksQuery = useQuery({
    queryKey: ["me", "bookmarks"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/me/bookmarks");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
  });

  const removeMutation = useMutation({
    mutationFn: async (roleSlug: string) => {
      const { error } = await apiClient.DELETE("/me/bookmarks/{role_slug}", {
        params: { path: { role_slug: roleSlug } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["me", "bookmarks"] });
    },
  });

  const bookmarks = bookmarksQuery.data ?? [];

  return (
    <div className="apple-card max-w-[960px] space-y-6 p-6 sm:p-8">
      <div className="border-b border-[#e8e8ed] pb-6">
        <h1 className="apple-display text-3xl text-[#1d1d1f]">Bookmark Role</h1>
        <p className="mt-1.5 text-sm text-[#515154]">
          Role incaran yang kamu simpan untuk pemantauan cepat dari waktu ke
          waktu.
        </p>
      </div>

      {bookmarksQuery.isError && (
        <ErrorFallback
          message={extractErrorMessage(bookmarksQuery.error)}
          onRetry={() => void bookmarksQuery.refetch()}
        />
      )}

      {bookmarksQuery.isLoading ? (
        <div className="space-y-3">
          {Array.from({ length: 3 }).map((_, i) => (
            <div
              key={i}
              className="h-24 animate-pulse rounded-2xl bg-[#f5f5f7]"
            />
          ))}
        </div>
      ) : bookmarks.length === 0 ? (
        <EmptyState
          title="Belum ada role yang di-bookmark"
          description="Buka Dashboard, pilih role yang kamu minati, lalu klik tombol Bookmark Role."
        />
      ) : (
        <ul className="space-y-3">
          {bookmarks.map((b) => (
            <li
              key={b.role_slug}
              className="flex flex-col justify-between gap-4 rounded-2xl bg-[#f5f5f7] p-5 sm:flex-row sm:items-center"
            >
              <div>
                <h2 className="text-lg font-semibold text-[#1d1d1f]">
                  {b.role_name}
                </h2>
                <p className="apple-tabular mt-1 text-sm text-[#515154]">
                  {b.total_jobs_analyzed.toLocaleString("id-ID")} lowongan
                  teranalisis (dari {b.total_jobs.toLocaleString("id-ID")}) ·{" "}
                  {formatJakartaDate(b.created_at)} WIB
                </p>
              </div>

              <div className="flex flex-wrap gap-2">
                <Link
                  href={`/?role=${encodeURIComponent(b.role_slug)}`}
                  className="apple-pill-subtle"
                >
                  Dashboard
                </Link>
                <Link
                  href={`/analyzer?role=${encodeURIComponent(b.role_slug)}`}
                  className="apple-pill-primary"
                >
                  Cek Skill Gap
                </Link>
                <button
                  type="button"
                  disabled={removeMutation.isPending}
                  onClick={() => removeMutation.mutate(b.role_slug)}
                  className="min-h-[44px] rounded-full border border-[#c92a2a] px-4 text-sm font-medium text-[#c92a2a] hover:bg-[#fff5f5]"
                >
                  Hapus
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
