"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiClient, extractErrorMessage } from "@/lib/api-client";
import { useAuthStore } from "@/features/auth/store";
import {
  loadGuestSkills,
  removeIgnoredGuestSkills,
  saveGuestSkills,
} from "@/lib/guest-storage";
import { SiteHeader } from "@/components/layout/SiteHeader";
import { SiteFooter } from "@/components/layout/SiteFooter";
import {
  ColdStartNotice,
  EmptyState,
  ErrorFallback,
  LowSampleBanner,
  StaleDataBanner,
  formatJakartaDate,
} from "@/components/shared/StateBanners";
import type { components } from "@/types/api.gen";

type ExperienceLevel = components["schemas"]["ExperienceLevel"];
type SkillGapResponse = components["schemas"]["SkillGapResponse"];

const LEVEL_CHOICES: Array<{ value: ExperienceLevel; label: string }> = [
  { value: "intern", label: "Magang (Intern)" },
  { value: "entry", label: "Entry Level" },
  { value: "mid", label: "Mid Level" },
  { value: "senior", label: "Senior" },
];

export function AnalyzerClient() {
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const user = useAuthStore((s) => s.user);
  const bootstrapping = useAuthStore((s) => s.bootstrapping);

  const initialRole = searchParams.get("role")?.trim().toLowerCase() || "swe";
  const [roleSlug, setRoleSlug] = useState(initialRole);
  const [levels, setLevels] = useState<ExperienceLevel[]>([]);
  const [selectedSlugs, setSelectedSlugs] = useState<string[]>([]);
  const [searchInput, setSearchInput] = useState("");
  const [debouncedQuery, setDebouncedQuery] = useState("");
  const [result, setResult] = useState<SkillGapResponse | null>(null);
  const [statusMessage, setStatusMessage] = useState<string | null>(null);
  const initializedForUser = useRef<string | null>(null);

  useEffect(() => {
    const t = window.setTimeout(
      () => setDebouncedQuery(searchInput.trim().toLowerCase()),
      300,
    );
    return () => window.clearTimeout(t);
  }, [searchInput]);

  const rolesQuery = useQuery({
    queryKey: ["roles"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/roles");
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

  const meQuery = useQuery({
    queryKey: ["me"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/me");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
    enabled: Boolean(user),
  });

  useEffect(() => {
    if (bootstrapping) return;
    if (user) {
      if (meQuery.data && initializedForUser.current !== user.id) {
        setSelectedSlugs(meQuery.data.skills.map((s) => s.slug));
        initializedForUser.current = user.id;
      }
    } else if (initializedForUser.current !== "guest") {
      setSelectedSlugs(loadGuestSkills());
      initializedForUser.current = "guest";
    }
  }, [bootstrapping, user, meQuery.data]);

  useEffect(() => {
    if (bootstrapping || user || initializedForUser.current !== "guest") return;
    saveGuestSkills(selectedSlugs);
  }, [bootstrapping, user, selectedSlugs]);

  const allSkills = useMemo(() => skillsQuery.data ?? [], [skillsQuery.data]);
  const skillBySlug = useMemo(
    () => new Map(allSkills.map((s) => [s.slug, s])),
    [allSkills],
  );

  const filteredSkills = useMemo(() => {
    const q = debouncedQuery;
    const base = q
      ? allSkills.filter(
          (s) =>
            s.name.toLowerCase().includes(q) ||
            s.slug.toLowerCase().includes(q) ||
            s.category.toLowerCase().includes(q),
        )
      : allSkills;
    return base.slice(0, 28);
  }, [allSkills, debouncedQuery]);

  const analyzeMutation = useMutation({
    mutationFn: async () => {
      const { data, error } = await apiClient.POST("/analyzer/skill-gap", {
        body: {
          role_slug: roleSlug,
          skill_slugs: selectedSlugs,
          levels: levels.length > 0 ? levels : undefined,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: (data) => {
      setResult(data);
      setStatusMessage(null);
      if (!user && data.data.ignored_skill_slugs.length > 0) {
        const cleaned = removeIgnoredGuestSkills(data.data.ignored_skill_slugs);
        setSelectedSlugs(cleaned);
      }
    },
  });

  const saveProfileMutation = useMutation({
    mutationFn: async () => {
      const { data, error } = await apiClient.PUT("/me/skills", {
        body: { skill_slugs: selectedSlugs },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["me"] });
      setStatusMessage("Daftar skill berhasil disimpan ke profil kamu.");
    },
  });

  const saveHistoryMutation = useMutation({
    mutationFn: async () => {
      const { data, error } = await apiClient.POST("/me/history", {
        body: {
          role_slug: roleSlug,
          skill_slugs: selectedSlugs,
          levels: levels.length > 0 ? levels : undefined,
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["me", "history"] });
      setStatusMessage("Snapshot analisis berhasil disimpan ke Riwayat.");
    },
  });

  const toggleSkill = (slug: string) => {
    setSelectedSlugs((prev) => {
      if (prev.includes(slug)) return prev.filter((s) => s !== slug);
      if (prev.length >= 100) return prev;
      return [...prev, slug];
    });
  };

  const toggleLevel = (lvl: ExperienceLevel) => {
    setLevels((prev) =>
      prev.includes(lvl) ? prev.filter((l) => l !== lvl) : [...prev, lvl],
    );
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    analyzeMutation.mutate();
  };

  return (
    <>
      <SiteHeader />

      <main id="main-content" className="flex-1">
        <section className="bg-white px-4 pt-12 pb-10 sm:px-6 sm:pt-16">
          <div className="mx-auto max-w-[1080px]">
            <p className="text-xs font-semibold uppercase tracking-wider text-[#0066cc]">
              Skill Gap Analyzer
            </p>
            <h1
              className="apple-display mt-2 text-[#1d1d1f]"
              style={{ fontSize: "clamp(34px, 4.4vw, 54px)" }}
            >
              Ukur kesiapanmu.{" "}
              <span className="text-[#6e6e73]">Fokus pada yang penting.</span>
            </h1>
            <p className="mt-3 max-w-[60ch] text-base text-[#515154]">
              Pilih role tujuan dan skill yang sudah kamu kuasai untuk menghitung
              Weighted Match Score terhadap 15 kebutuhan teratas industri.
            </p>
          </div>
        </section>

        <section className="bg-[#f5f5f7] px-4 py-12 sm:px-6 sm:py-16">
          <div className="mx-auto grid max-w-[1080px] grid-cols-1 gap-8 lg:grid-cols-12 lg:items-start">
            {/* Left Input Card */}
            <form
              onSubmit={handleSubmit}
              className="apple-card space-y-6 p-6 sm:p-7 lg:col-span-5"
            >
              <div>
                <label
                  htmlFor="analyzer-role"
                  className="mb-2 block text-sm font-semibold text-[#1d1d1f]"
                >
                  1. Role Incaran
                </label>
                <select
                  id="analyzer-role"
                  value={roleSlug}
                  onChange={(e) => setRoleSlug(e.target.value)}
                  className="apple-input"
                >
                  {(rolesQuery.data ?? []).map((r) => (
                    <option key={r.slug} value={r.slug}>
                      {r.name} ({r.total_jobs_analyzed} lowongan)
                    </option>
                  ))}
                  {!rolesQuery.data && (
                    <option value={roleSlug}>{roleSlug}</option>
                  )}
                </select>
              </div>

              <fieldset>
                <legend className="mb-2 block text-sm font-semibold text-[#1d1d1f]">
                  2. Filter Level (opsional)
                </legend>
                <div className="grid grid-cols-2 gap-2">
                  {LEVEL_CHOICES.map((lvl) => {
                    const checked = levels.includes(lvl.value);
                    return (
                      <label
                        key={lvl.value}
                        className={`flex min-h-[44px] items-center gap-2.5 rounded-xl border px-3 text-sm transition-colors ${
                          checked
                            ? "border-[#0071e3] bg-[#eef5ff] text-[#1d1d1f]"
                            : "border-[#d2d2d7] bg-white text-[#515154] hover:border-[#86868b]"
                        }`}
                      >
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() => toggleLevel(lvl.value)}
                          className="h-4 w-4 accent-[#0071e3]"
                        />
                        <span>{lvl.label}</span>
                      </label>
                    );
                  })}
                </div>
              </fieldset>

              <div>
                <div className="mb-2 flex items-center justify-between">
                  <label
                    htmlFor="analyzer-skill-search"
                    className="text-sm font-semibold text-[#1d1d1f]"
                  >
                    3. Skill Kamu ({selectedSlugs.length}/100)
                  </label>
                  {selectedSlugs.length > 0 && (
                    <button
                      type="button"
                      onClick={() => setSelectedSlugs([])}
                      className="text-xs font-medium text-[#0066cc] hover:underline"
                    >
                      Kosongkan
                    </button>
                  )}
                </div>

                <input
                  id="analyzer-skill-search"
                  type="search"
                  value={searchInput}
                  onChange={(e) => setSearchInput(e.target.value)}
                  placeholder="Cari skill (mis. React, Go, SQL, Figma)..."
                  className="apple-input"
                />

                {selectedSlugs.length > 0 && (
                  <div className="mt-3 flex flex-wrap gap-2">
                    {selectedSlugs.map((slug) => (
                      <button
                        key={slug}
                        type="button"
                        onClick={() => toggleSkill(slug)}
                        aria-label={`Hapus ${skillBySlug.get(slug)?.name ?? slug}`}
                        className="inline-flex min-h-[36px] items-center gap-1.5 rounded-full bg-[#1d1d1f] px-3.5 text-xs font-medium text-white hover:bg-[#c92a2a]"
                      >
                        <span>{skillBySlug.get(slug)?.name ?? slug}</span>
                        <span aria-hidden="true">×</span>
                      </button>
                    ))}
                  </div>
                )}

                <div className="mt-3 rounded-2xl bg-[#f5f5f7] p-3.5">
                  <p className="mb-2 text-xs text-[#515154]">
                    {skillsQuery.isLoading
                      ? "Memuat daftar skill..."
                      : "Pilih skill dari daftar di bawah:"}
                  </p>
                  <div className="flex max-h-[210px] flex-wrap gap-1.5 overflow-y-auto">
                    {filteredSkills.map((sk) => {
                      const active = selectedSlugs.includes(sk.slug);
                      return (
                        <button
                          key={sk.slug}
                          type="button"
                          aria-pressed={active}
                          onClick={() => toggleSkill(sk.slug)}
                          className={`min-h-[36px] rounded-full border px-3 text-xs font-medium transition-colors ${
                            active
                              ? "border-[#0071e3] bg-[#0071e3] text-white"
                              : "border-[#d2d2d7] bg-white text-[#1d1d1f] hover:border-[#1d1d1f]"
                          }`}
                        >
                          {sk.name}
                        </button>
                      );
                    })}
                    {!skillsQuery.isLoading && filteredSkills.length === 0 && (
                      <p className="text-xs text-[#515154]">
                        Skill tidak ditemukan untuk &ldquo;{debouncedQuery}
                        &rdquo;.
                      </p>
                    )}
                  </div>
                </div>

                {!user && (
                  <p className="mt-2.5 text-xs text-[#6e6e73]">
                    Pilihan skill tersimpan otomatis di browser ini.{" "}
                    <Link
                      href="/login"
                      className="font-medium text-[#0066cc] hover:underline"
                    >
                      Masuk
                    </Link>{" "}
                    untuk menyimpan riwayat progres.
                  </p>
                )}
              </div>

              <div className="flex flex-wrap gap-2.5">
                <button
                  type="submit"
                  disabled={analyzeMutation.isPending}
                  className="apple-pill-primary flex-1"
                >
                  {analyzeMutation.isPending
                    ? "Menghitung..."
                    : "Hitung Match Score"}
                </button>

                {user && (
                  <button
                    type="button"
                    disabled={saveProfileMutation.isPending}
                    onClick={() => saveProfileMutation.mutate()}
                    className="apple-pill-subtle"
                  >
                    {saveProfileMutation.isPending
                      ? "Menyimpan..."
                      : "Simpan Profil"}
                  </button>
                )}
              </div>

              {statusMessage && (
                <p
                  role="status"
                  className="rounded-2xl border border-[#0071e3]/30 bg-[#eef5ff] px-4 py-2.5 text-sm text-[#1d1d1f]"
                >
                  {statusMessage}
                </p>
              )}
            </form>

            {/* Right Results Card */}
            <div className="lg:col-span-7">
              <ColdStartNotice isLoading={analyzeMutation.isPending} />

              {analyzeMutation.isError && (
                <ErrorFallback
                  message={extractErrorMessage(analyzeMutation.error)}
                  onRetry={() => analyzeMutation.mutate()}
                />
              )}

              {!result &&
                !analyzeMutation.isPending &&
                !analyzeMutation.isError && (
                  <div className="apple-card p-8">
                    <EmptyState
                      title="Siap menghitung kecocokan skill"
                      description="Pilih role incaran dan skill yang sudah kamu kuasai di panel kiri, lalu klik Hitung Match Score."
                    />
                  </div>
                )}

              {result && (
                <div className="apple-card space-y-6 p-6 sm:p-8">
                  {result.meta.data_stale && (
                    <StaleDataBanner dataAsOf={result.meta.data_as_of} />
                  )}
                  {result.meta.low_sample_warning && (
                    <LowSampleBanner count={result.meta.total_jobs_analyzed} />
                  )}

                  <div className="flex flex-wrap items-end justify-between gap-4 border-b border-[#e8e8ed] pb-6">
                    <div>
                      <p className="text-xs font-semibold uppercase tracking-wider text-[#6e6e73]">
                        Weighted Match Score (Top {result.data.top_n}{" "}
                        {result.data.role.name})
                      </p>
                      <p className="apple-display apple-tabular mt-1 text-6xl text-[#1d1d1f] sm:text-7xl">
                        {result.data.match_score.toFixed(2)}%
                      </p>
                      <p className="mt-2 text-xs text-[#6e6e73]">
                        Berdasarkan{" "}
                        {result.meta.total_jobs_analyzed.toLocaleString("id-ID")}{" "}
                        lowongan · per{" "}
                        {formatJakartaDate(result.meta.data_as_of)} WIB
                      </p>
                    </div>

                    {user ? (
                      <button
                        type="button"
                        disabled={saveHistoryMutation.isPending}
                        onClick={() => saveHistoryMutation.mutate()}
                        className="apple-pill-primary"
                      >
                        {saveHistoryMutation.isPending
                          ? "Menyimpan..."
                          : "Simpan ke Riwayat"}
                      </button>
                    ) : (
                      <Link
                        href="/login?next=/analyzer"
                        className="apple-pill-outline"
                      >
                        Masuk untuk Simpan
                      </Link>
                    )}
                  </div>

                  {/* Missing Priority Skills */}
                  <div>
                    <h2 className="text-base font-semibold text-[#1d1d1f]">
                      Prioritas Belajar Berikutnya (
                      {result.data.missing_priority_skills.length})
                    </h2>
                    {result.data.missing_priority_skills.length === 0 ? (
                      <p className="mt-2 text-sm text-[#515154]">
                        Seluruh skill pada Top {result.data.top_n} role ini
                        sudah kamu kuasai.
                      </p>
                    ) : (
                      <ul className="mt-3 space-y-2.5">
                        {result.data.missing_priority_skills.map((s) => (
                          <li
                            key={s.skill_slug}
                            className="rounded-2xl bg-[#f5f5f7] px-4 py-3.5"
                          >
                            <div className="flex items-center justify-between gap-2 text-sm">
                              <span className="font-medium text-[#1d1d1f]">
                                {s.skill_name}{" "}
                                <span className="font-normal text-[#6e6e73]">
                                  ({s.category})
                                </span>
                              </span>
                              <span className="apple-tabular font-semibold text-[#0066cc]">
                                {s.demand_percentage}% ({s.demand_count})
                              </span>
                            </div>
                            <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[#e2e2e7]">
                              <div
                                className="h-full rounded-full bg-[#0071e3]"
                                style={{
                                  width: `${Math.min(100, s.demand_percentage)}%`,
                                }}
                              />
                            </div>
                          </li>
                        ))}
                      </ul>
                    )}
                  </div>

                  {/* Matched Skills */}
                  <div>
                    <h2 className="text-base font-semibold text-[#1d1d1f]">
                      Skill Sudah Cocok ({result.data.matched_skills.length})
                    </h2>
                    {result.data.matched_skills.length === 0 ? (
                      <p className="mt-2 text-sm text-[#515154]">
                        Belum ada skill milikmu yang masuk Top{" "}
                        {result.data.top_n} role ini.
                      </p>
                    ) : (
                      <div className="mt-3 flex flex-wrap gap-2">
                        {result.data.matched_skills.map((s) => (
                          <span
                            key={s.skill_slug}
                            className="apple-tabular rounded-full bg-[#eef5ff] px-3.5 py-1.5 text-sm font-medium text-[#0066cc]"
                          >
                            {s.skill_name} · {s.demand_percentage}%
                          </span>
                        ))}
                      </div>
                    )}
                  </div>

                  {/* Other Owned Skills */}
                  {result.data.other_owned_skills.length > 0 && (
                    <div className="border-t border-[#e8e8ed] pt-5">
                      <h2 className="text-sm font-semibold text-[#1d1d1f]">
                        Skill Lain di Luar Top {result.data.top_n}
                      </h2>
                      <p className="mt-1 text-xs text-[#6e6e73]">
                        Ditampilkan sebagai konteks dan tidak dihitung dalam
                        Match Score agar skor tetap berada pada 0 sampai 100%.
                      </p>
                      <div className="mt-2.5 flex flex-wrap gap-2">
                        {result.data.other_owned_skills.map((s) => (
                          <span
                            key={s.skill_slug}
                            className="apple-tabular rounded-full bg-[#f5f5f7] px-3 py-1 text-xs text-[#515154]"
                          >
                            {s.skill_name} ({s.demand_percentage}%)
                          </span>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>
        </section>
      </main>

      <SiteFooter />
    </>
  );
}
