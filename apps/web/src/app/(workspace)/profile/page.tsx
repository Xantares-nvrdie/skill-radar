"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient, extractErrorMessage } from "@/lib/api-client";
import { EmptyState, ErrorFallback } from "@/components/shared/StateBanners";

export default function ProfileSkillsPage() {
  const queryClient = useQueryClient();
  const [draftSlugs, setDraftSlugs] = useState<string[] | null>(null);
  const [search, setSearch] = useState("");
  const [notice, setNotice] = useState<string | null>(null);

  const meQuery = useQuery({
    queryKey: ["me"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/me");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
  });

  const skillsQuery = useQuery({
    queryKey: ["skills"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/skills");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
  });

  const savedSlugs = useMemo(
    () => (meQuery.data?.skills ?? []).map((s) => s.slug),
    [meQuery.data],
  );
  const selectedSlugs = draftSlugs ?? savedSlugs;

  const saveMutation = useMutation({
    mutationFn: async () => {
      const { data, error } = await apiClient.PUT("/me/skills", {
        body: { skill_slugs: selectedSlugs },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
    onSuccess: (saved) => {
      setDraftSlugs(saved.skills.map((s) => s.slug));
      void queryClient.invalidateQueries({ queryKey: ["me"] });
      setNotice(`Berhasil menyimpan ${saved.skills.length} skill ke profil.`);
    },
  });

  const allSkills = useMemo(() => skillsQuery.data ?? [], [skillsQuery.data]);
  const filteredSkills = useMemo(() => {
    const q = search.trim().toLowerCase();
    const list = q
      ? allSkills.filter(
          (s) =>
            s.name.toLowerCase().includes(q) ||
            s.slug.toLowerCase().includes(q) ||
            s.category.toLowerCase().includes(q),
        )
      : allSkills;
    return list.slice(0, 40);
  }, [allSkills, search]);

  const toggleSkill = (slug: string) => {
    setNotice(null);
    setDraftSlugs((prev) => {
      const base = prev ?? savedSlugs;
      if (base.includes(slug)) return base.filter((s) => s !== slug);
      if (base.length >= 100) return base;
      return [...base, slug];
    });
  };

  return (
    <div className="apple-card max-w-[920px] space-y-6 p-6 sm:p-8">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[#e8e8ed] pb-6">
        <div>
          <h1 className="apple-display text-3xl text-[#1d1d1f]">
            Profil Skill Saya
          </h1>
          <p className="mt-1.5 text-sm text-[#515154]">
            Daftar skill ini otomatis mengisi Skill Gap Analyzer saat kamu
            membukanya.
          </p>
        </div>
        <Link href="/analyzer" className="apple-pill-outline">
          Buka Analyzer
        </Link>
      </div>

      {meQuery.isError && (
        <ErrorFallback
          message={extractErrorMessage(meQuery.error)}
          onRetry={() => void meQuery.refetch()}
        />
      )}

      {meQuery.isLoading ? (
        <div className="h-40 animate-pulse rounded-2xl bg-[#f5f5f7]" />
      ) : (
        <div className="space-y-5">
          <div>
            <label
              htmlFor="profile-skill-search"
              className="mb-2 block text-sm font-medium text-[#1d1d1f]"
            >
              Cari dan pilih skill ({selectedSlugs.length}/100)
            </label>
            <input
              id="profile-skill-search"
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Ketik nama skill (mis. Go, Python, React, SQL)..."
              className="apple-input max-w-md"
            />
          </div>

          {selectedSlugs.length === 0 ? (
            <EmptyState
              title="Belum ada skill tersimpan"
              description="Pilih skill yang sudah kamu kuasai dari daftar di bawah, lalu klik Simpan Daftar Skill."
            />
          ) : (
            <div className="flex flex-wrap gap-2">
              {selectedSlugs.map((slug) => {
                const label =
                  allSkills.find((s) => s.slug === slug)?.name ?? slug;
                return (
                  <button
                    key={slug}
                    type="button"
                    onClick={() => toggleSkill(slug)}
                    aria-label={`Hapus ${label}`}
                    className="inline-flex min-h-[36px] items-center gap-1.5 rounded-full bg-[#1d1d1f] px-3.5 text-xs font-medium text-white hover:bg-[#c92a2a]"
                  >
                    <span>{label}</span>
                    <span aria-hidden="true">×</span>
                  </button>
                );
              })}
            </div>
          )}

          <div className="rounded-2xl bg-[#f5f5f7] p-4">
            <div className="flex max-h-[260px] flex-wrap gap-2 overflow-y-auto">
              {filteredSkills.map((sk) => {
                const active = selectedSlugs.includes(sk.slug);
                return (
                  <button
                    key={sk.slug}
                    type="button"
                    aria-pressed={active}
                    onClick={() => toggleSkill(sk.slug)}
                    className={`min-h-[36px] rounded-full border px-3.5 text-xs font-medium transition-colors ${
                      active
                        ? "border-[#0071e3] bg-[#0071e3] text-white"
                        : "border-[#d2d2d7] bg-white text-[#1d1d1f] hover:border-[#1d1d1f]"
                    }`}
                  >
                    {sk.name}
                  </button>
                );
              })}
            </div>
          </div>

          {notice && (
            <p
              role="status"
              className="rounded-2xl border border-[#0071e3]/30 bg-[#eef5ff] px-4 py-2.5 text-sm text-[#1d1d1f]"
            >
              {notice}
            </p>
          )}
          {saveMutation.isError && (
            <ErrorFallback
              message={extractErrorMessage(saveMutation.error)}
              onRetry={() => saveMutation.mutate()}
            />
          )}

          <button
            type="button"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
            className="apple-pill-primary"
          >
            {saveMutation.isPending ? "Menyimpan..." : "Simpan Daftar Skill"}
          </button>
        </div>
      )}
    </div>
  );
}
