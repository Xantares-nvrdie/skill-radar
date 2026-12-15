"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { apiClient, extractErrorMessage } from "@/lib/api-client";
import { useAuthStore } from "@/features/auth/store";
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

type WorkModeFilter = components["schemas"]["WorkModeFilter"];

const VALID_WORK_MODES = new Set<string>(["WFO", "Hybrid", "Remote"]);

const LEVEL_TABS = [
  { id: "all", label: "Semua Level", query: "" },
  { id: "intern-entry", label: "Magang & Entry", query: "intern,entry" },
  { id: "intern", label: "Khusus Magang", query: "intern" },
  { id: "mid-senior", label: "Mid & Senior", query: "mid,senior" },
] as const;

const LIMIT_OPTIONS = [15, 25, 50] as const;

const LEVEL_BADGE_LABELS: Record<string, string> = {
  intern: "Magang",
  entry: "Entry",
  mid: "Mid",
  senior: "Senior",
  unknown: "Umum",
};

export function DashboardClient() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const user = useAuthStore((s) => s.user);

  const [showTable, setShowTable] = useState(false);

  const rolesQuery = useQuery({
    queryKey: ["roles"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/roles");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
  });

  const roles = useMemo(() => rolesQuery.data ?? [], [rolesQuery.data]);

  const activeRole = useMemo(() => {
    const param = searchParams.get("role")?.trim().toLowerCase() ?? "";
    if (roles.length === 0) return param || "swe";
    if (roles.some((r) => r.slug === param)) return param;
    return roles[0]?.slug ?? "swe";
  }, [searchParams, roles]);

  const activeLevelQuery = useMemo(() => {
    const raw = searchParams.get("level")?.trim().toLowerCase() ?? "";
    if (!raw) return "";
    const allowed = new Set(["intern", "entry", "mid", "senior"]);
    const valid = raw
      .split(",")
      .map((s) => s.trim())
      .filter((s) => allowed.has(s));
    return Array.from(new Set(valid)).join(",");
  }, [searchParams]);

  const activeWorkMode = useMemo<WorkModeFilter | undefined>(() => {
    const raw = searchParams.get("work_mode")?.trim() ?? "";
    return VALID_WORK_MODES.has(raw) ? (raw as WorkModeFilter) : undefined;
  }, [searchParams]);

  const activeLocation = searchParams.get("location")?.trim() || undefined;

  const activeLimit = useMemo(() => {
    const parsed = Number(searchParams.get("limit"));
    if (Number.isInteger(parsed) && parsed >= 5 && parsed <= 50) return parsed;
    return 15;
  }, [searchParams]);

  const updateParams = useCallback(
    (updates: Record<string, string | undefined>) => {
      const next = new URLSearchParams(searchParams.toString());
      for (const [k, v] of Object.entries(updates)) {
        if (!v) next.delete(k);
        else next.set(k, v);
      }
      const qs = next.toString();
      router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
    },
    [pathname, router, searchParams],
  );

  const locationsQuery = useQuery({
    queryKey: ["locations", activeRole, activeLevelQuery],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/locations", {
        params: {
          query: {
            role: activeRole,
            level: activeLevelQuery || undefined,
          },
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    enabled: Boolean(activeRole),
  });

  const overviewQuery = useQuery({
    queryKey: [
      "overview",
      activeRole,
      activeLevelQuery,
      activeWorkMode ?? "",
      activeLocation ?? "",
      activeLimit,
    ],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/analytics/overview", {
        params: {
          query: {
            role: activeRole,
            level: activeLevelQuery || undefined,
            work_mode: activeWorkMode,
            location: activeLocation,
            limit: activeLimit,
          },
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    enabled: Boolean(activeRole),
  });

  const bookmarksQuery = useQuery({
    queryKey: ["me", "bookmarks"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/me/bookmarks");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
    enabled: Boolean(user),
  });

  const isBookmarked = useMemo(
    () => (bookmarksQuery.data ?? []).some((b) => b.role_slug === activeRole),
    [bookmarksQuery.data, activeRole],
  );

  const bookmarkMutation = useMutation({
    mutationFn: async () => {
      if (isBookmarked) {
        const { error } = await apiClient.DELETE("/me/bookmarks/{role_slug}", {
          params: { path: { role_slug: activeRole } },
        });
        if (error) throw new Error(extractErrorMessage(error));
      } else {
        const { error } = await apiClient.PUT("/me/bookmarks/{role_slug}", {
          params: { path: { role_slug: activeRole } },
        });
        if (error) throw new Error(extractErrorMessage(error));
      }
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["me", "bookmarks"] });
    },
  });

  const totalIndexedAcrossRoles = useMemo(
    () => roles.reduce((acc, r) => acc + r.total_jobs_analyzed, 0),
    [roles],
  );

  const overview = overviewQuery.data?.data;
  const meta = overviewQuery.data?.meta;
  const topSkills = overview?.top_skills ?? [];
  const sourceDistribution = overview?.source_distribution ?? [];
  const sampleJobs = overview?.sample_jobs ?? [];
  const chartSkills = topSkills.slice(0, 10);
  const roleLabel =
    overview?.role.name ??
    roles.find((r) => r.slug === activeRole)?.name ??
    activeRole;

  const hasActiveFilters = Boolean(
    activeLevelQuery || activeWorkMode || activeLocation || activeLimit !== 15,
  );

  const resetFilters = () => {
    updateParams({
      level: undefined,
      work_mode: undefined,
      location: undefined,
      limit: undefined,
    });
  };

  return (
    <>
      <SiteHeader />

      <main id="main-content" className="flex-1">
        {/* 1. APPLE CLEAN CENTERED HERO */}
        <section className="bg-white px-4 pt-12 pb-12 sm:px-6 sm:pt-20 sm:pb-16">
          <div className="mx-auto max-w-[920px] text-center">
            <p className="apple-tabular text-sm font-medium text-[#515154]">
              {rolesQuery.isLoading
                ? "Memuat data pasar kerja 90 hari terakhir..."
                : rolesQuery.isError
                  ? "Data lowongan teknologi Indonesia · 90 hari aktif"
                  : `${totalIndexedAcrossRoles.toLocaleString("id-ID")} lowongan teranalisis · jendela 90 hari aktif`}
            </p>

            <h1
              className="apple-display mt-3 text-[#1d1d1f]"
              style={{ fontSize: "clamp(38px, 5.4vw, 66px)" }}
            >
              Peta skill nyata untuk{" "}
              <span className="text-[#6e6e73]">
                magang teknologi Indonesia.
              </span>
            </h1>

            <p className="mx-auto mt-5 max-w-[56ch] text-base leading-relaxed text-[#515154] sm:text-[19px]">
              Lihat skill yang paling sering diminta perusahaan teknologi,
              bandingkan dua role sekaligus, dan ukur kesiapanmu sebelum
              melamar.
            </p>

            <div className="mt-7 flex flex-col items-center justify-center gap-3 sm:flex-row">
              <Link
                href={`/analyzer?role=${encodeURIComponent(activeRole)}`}
                className="apple-pill-primary w-full sm:w-auto"
              >
                Analisis Skill Saya
              </Link>
              <Link
                href={`/compare?role_a=${encodeURIComponent(activeRole)}`}
                className="apple-pill-outline w-full sm:w-auto"
              >
                Bandingkan Role
              </Link>
            </div>

            {/* Apple Segmented Control for Roles */}
            <div className="mt-10 flex justify-center">
              {rolesQuery.isError ? (
                <div className="w-full max-w-xl">
                  <ErrorFallback
                    message={extractErrorMessage(rolesQuery.error)}
                    onRetry={() => void rolesQuery.refetch()}
                  />
                </div>
              ) : (
                <div
                  role="tablist"
                  aria-label="Pilih role pekerjaan"
                  className="inline-flex w-full flex-wrap items-center justify-center gap-1 rounded-[24px] bg-[#e8e8ed] p-1.5 sm:w-auto sm:rounded-full"
                >
                  {rolesQuery.isLoading
                    ? Array.from({ length: 5 }).map((_, i) => (
                        <div
                          key={i}
                          className="h-10 w-32 animate-pulse rounded-full bg-white/70"
                        />
                      ))
                    : roles.map((role) => {
                        const active = role.slug === activeRole;
                        return (
                          <button
                            key={role.slug}
                            type="button"
                            role="tab"
                            aria-selected={active}
                            onClick={() => updateParams({ role: role.slug })}
                            className={`min-h-[40px] rounded-full px-4 text-[13.5px] font-medium transition-all ${
                              active
                                ? "bg-white text-[#1d1d1f] shadow-xs"
                                : "text-[#515154] hover:text-[#1d1d1f]"
                            }`}
                          >
                            <span>{role.name}</span>
                            <span className="apple-tabular ml-1.5 text-xs text-[#6e6e73]">
                              {role.total_jobs_analyzed}
                            </span>
                          </button>
                        );
                      })}
                </div>
              )}
            </div>
          </div>
        </section>

        {/* 2. APPLE LIGHT GREY PRODUCT STAGE: LIVE SKILL DEMAND DASHBOARD */}
        <section
          aria-labelledby="dashboard-heading"
          className="bg-[#f5f5f7] px-4 py-14 sm:px-6 sm:py-20"
        >
          <div className="mx-auto max-w-[1080px] space-y-6">
            {/* Section header + bookmark */}
            <div className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
              <div>
                <p className="text-xs font-semibold uppercase tracking-wider text-[#0066cc]">
                  Skill Demand Dashboard
                </p>
                <h2
                  id="dashboard-heading"
                  className="apple-display mt-1 text-[#1d1d1f]"
                  style={{ fontSize: "clamp(28px, 3.4vw, 42px)" }}
                >
                  Permintaan skill di {roleLabel}.
                </h2>
              </div>

              {user && (
                <button
                  type="button"
                  disabled={bookmarkMutation.isPending}
                  onClick={() => bookmarkMutation.mutate()}
                  aria-pressed={isBookmarked}
                  className={
                    isBookmarked ? "apple-pill-primary" : "apple-pill-outline"
                  }
                >
                  {isBookmarked ? "Tersimpan di Bookmark" : "Bookmark Role"}
                </button>
              )}
            </div>

            {/* Level Pills + Dropdown Filters */}
            <div className="flex flex-col justify-between gap-4 lg:flex-row lg:items-end">
              <div
                role="tablist"
                aria-label="Filter level pengalaman"
                className="flex flex-wrap gap-2"
              >
                {LEVEL_TABS.map((tab) => {
                  const selected = tab.query === activeLevelQuery;
                  return (
                    <button
                      key={tab.id}
                      type="button"
                      role="tab"
                      aria-selected={selected}
                      onClick={() =>
                        updateParams({ level: tab.query || undefined })
                      }
                      className={`min-h-[40px] rounded-full px-4 text-sm font-medium transition-colors ${
                        selected
                          ? "bg-[#1d1d1f] text-white"
                          : "bg-white text-[#515154] hover:text-[#1d1d1f]"
                      }`}
                    >
                      {tab.label}
                    </button>
                  );
                })}
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <div>
                  <label
                    htmlFor="filter-work-mode"
                    className="mb-1 block text-xs font-medium text-[#515154]"
                  >
                    Mode Kerja
                  </label>
                  <select
                    id="filter-work-mode"
                    value={activeWorkMode ?? ""}
                    onChange={(e) =>
                      updateParams({ work_mode: e.target.value || undefined })
                    }
                    className="apple-input min-w-[140px]"
                  >
                    <option value="">Semua mode</option>
                    <option value="WFO">WFO</option>
                    <option value="Hybrid">Hybrid</option>
                    <option value="Remote">Remote</option>
                  </select>
                </div>

                <div>
                  <label
                    htmlFor="filter-location"
                    className="mb-1 block text-xs font-medium text-[#515154]"
                  >
                    Kota
                  </label>
                  <select
                    id="filter-location"
                    value={activeLocation ?? ""}
                    onChange={(e) =>
                      updateParams({ location: e.target.value || undefined })
                    }
                    className="apple-input min-w-[160px]"
                  >
                    <option value="">Semua kota</option>
                    {(locationsQuery.data?.data ?? []).map((loc) => (
                      <option key={loc.location} value={loc.location}>
                        {loc.location} ({loc.job_count})
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label
                    htmlFor="filter-limit"
                    className="mb-1 block text-xs font-medium text-[#515154]"
                  >
                    Jumlah Skill
                  </label>
                  <select
                    id="filter-limit"
                    value={activeLimit}
                    onChange={(e) =>
                      updateParams({
                        limit:
                          Number(e.target.value) === 15
                            ? undefined
                            : e.target.value,
                      })
                    }
                    className="apple-input min-w-[130px]"
                  >
                    {LIMIT_OPTIONS.map((n) => (
                      <option key={n} value={n}>
                        Top {n}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
            </div>

            {hasActiveFilters && (
              <div>
                <button
                  type="button"
                  onClick={resetFilters}
                  className="text-sm font-medium text-[#0066cc] hover:underline"
                >
                  Reset semua filter
                </button>
              </div>
            )}

            {/* Status & Guard Banners */}
            <ColdStartNotice isLoading={overviewQuery.isLoading} />
            {meta?.data_stale && <StaleDataBanner dataAsOf={meta.data_as_of} />}
            {meta?.low_sample_warning && (
              <LowSampleBanner count={meta.total_jobs_analyzed} />
            )}

            {/* Main Elevated White Chart Card */}
            <div className="apple-card p-6 sm:p-8">
              <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[#e8e8ed] pb-5">
                <div>
                  <h3 className="text-lg font-semibold tracking-[-0.015em] text-[#1d1d1f]">
                    Persentase kemunculan skill pada lowongan {roleLabel}
                  </h3>
                  <p className="mt-0.5 text-sm text-[#6e6e73]">
                    Diurutkan dari frekuensi tertinggi dalam jendela 90 hari
                    aktif.
                  </p>
                </div>
                <button
                  type="button"
                  aria-pressed={showTable}
                  onClick={() => setShowTable((v) => !v)}
                  className="apple-pill-subtle min-h-[38px] px-4 text-xs"
                >
                  {showTable ? "Tampilkan grafik" : "Lihat tabel lengkap"}
                </button>
              </div>

              {overviewQuery.isLoading ? (
                <div
                  aria-label="Memuat data skill"
                  className="mt-6 space-y-3.5"
                >
                  {Array.from({ length: 7 }).map((_, i) => (
                    <div
                      key={i}
                      className="h-8 animate-pulse rounded-lg bg-[#f5f5f7]"
                      style={{ width: `${94 - i * 9}%` }}
                    />
                  ))}
                </div>
              ) : overviewQuery.isError ? (
                <div className="mt-6">
                  <ErrorFallback
                    message={extractErrorMessage(overviewQuery.error)}
                    onRetry={() => void overviewQuery.refetch()}
                  />
                </div>
              ) : topSkills.length === 0 ? (
                <div className="mt-6">
                  <EmptyState
                    title="Belum ada skill pada kombinasi filter ini"
                    description="Coba ubah mode kerja, pilih semua kota, atau ganti level pengalaman untuk melihat data yang tersedia."
                    actionLabel={hasActiveFilters ? "Reset filter" : undefined}
                    onAction={hasActiveFilters ? resetFilters : undefined}
                  />
                </div>
              ) : showTable ? (
                <div className="mt-5 overflow-x-auto">
                  <table className="w-full border-collapse text-left text-sm">
                    <thead>
                      <tr className="border-b border-[#e8e8ed] text-xs font-medium text-[#6e6e73]">
                        <th className="py-2.5 pr-4">#</th>
                        <th className="py-2.5 pr-4">Skill</th>
                        <th className="py-2.5 pr-4">Kategori</th>
                        <th className="py-2.5 pr-4 text-right">Lowongan</th>
                        <th className="py-2.5 text-right">Demand</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-[#f0f0f3]">
                      {topSkills.map((s) => (
                        <tr key={s.skill_slug}>
                          <td className="apple-tabular py-3 pr-4 text-[#6e6e73]">
                            {s.rank}
                          </td>
                          <td className="py-3 pr-4 font-medium text-[#1d1d1f]">
                            {s.skill_name}
                          </td>
                          <td className="py-3 pr-4 text-[#515154]">
                            {s.category}
                          </td>
                          <td className="apple-tabular py-3 pr-4 text-right text-[#515154]">
                            {s.demand_count}
                          </td>
                          <td className="apple-tabular py-3 text-right font-semibold text-[#0066cc]">
                            {s.demand_percentage}%
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <div className="mt-6">
                  <div className="h-[380px] w-full">
                    <ResponsiveContainer width="100%" height="100%">
                      <BarChart
                        data={chartSkills}
                        layout="vertical"
                        margin={{ top: 4, right: 24, left: 8, bottom: 4 }}
                      >
                        <CartesianGrid
                          stroke="#f0f0f3"
                          strokeDasharray="3 3"
                          horizontal={false}
                        />
                        <XAxis
                          type="number"
                          domain={[0, 100]}
                          unit="%"
                          tick={{ fill: "#6e6e73", fontSize: 12 }}
                          axisLine={false}
                          tickLine={false}
                        />
                        <YAxis
                          type="category"
                          dataKey="skill_name"
                          width={112}
                          tick={{ fill: "#1d1d1f", fontSize: 13 }}
                          axisLine={false}
                          tickLine={false}
                        />
                        <Tooltip
                          formatter={(value) => [`${String(value)}%`, "Demand"]}
                          contentStyle={{
                            borderRadius: 12,
                            border: "1px solid #d2d2d7",
                            boxShadow: "0 8px 24px rgba(0,0,0,0.08)",
                            fontSize: 13,
                          }}
                        />
                        <Bar
                          dataKey="demand_percentage"
                          radius={[0, 8, 8, 0]}
                          barSize={24}
                          isAnimationActive={false}
                        >
                          {chartSkills.map((entry, idx) => (
                            <Cell
                              key={entry.skill_slug}
                              fill={
                                idx === 0
                                  ? "#0071e3"
                                  : idx < 3
                                    ? "#4d9ef0"
                                    : "#d2d2d7"
                              }
                            />
                          ))}
                        </Bar>
                      </BarChart>
                    </ResponsiveContainer>
                  </div>
                  {topSkills.length > 10 && (
                    <p className="mt-3 text-xs text-[#6e6e73]">
                      Menampilkan 10 teratas dari {topSkills.length} skill. Klik
                      &ldquo;Lihat tabel lengkap&rdquo; untuk seluruh daftar.
                    </p>
                  )}
                </div>
              )}
            </div>

            {/* 4-Column Macro Metrics Cards (Volume, Sources, Work Mode, Cities) */}
            {overview && meta && (
              <div className="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
                <div className="apple-card p-6">
                  <p className="text-xs font-medium text-[#6e6e73]">
                    Lowongan Teranalisis
                  </p>
                  <p className="apple-tabular mt-2 text-4xl font-semibold tracking-[-0.03em] text-[#1d1d1f]">
                    {meta.total_jobs_analyzed.toLocaleString("id-ID")}
                  </p>
                  <p className="apple-tabular mt-2 text-xs text-[#515154]">
                    dari {meta.total_jobs.toLocaleString("id-ID")} total
                    lowongan aktif
                  </p>
                  <p className="mt-3 border-t border-[#f0f0f3] pt-3 text-xs text-[#6e6e73]">
                    Pembaruan: {formatJakartaDate(meta.data_as_of)} WIB
                  </p>
                </div>

                <div className="apple-card p-6">
                  <p className="text-xs font-medium text-[#6e6e73]">
                    Sumber Lowongan
                  </p>
                  {sourceDistribution.length === 0 ? (
                    <p className="mt-3 text-sm text-[#515154]">
                      Belum ada data sumber pada filter ini.
                    </p>
                  ) : (
                    <ul className="mt-3 space-y-2.5 text-sm">
                      {sourceDistribution.map((src) => (
                        <li key={src.source}>
                          <div className="flex items-center justify-between gap-2 text-xs">
                            <span className="truncate font-medium text-[#1d1d1f]">
                              {src.source}
                            </span>
                            <span className="apple-tabular shrink-0 text-[#515154]">
                              {src.percentage}% ({src.job_count})
                            </span>
                          </div>
                          <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-[#f0f0f3]">
                            <div
                              className="h-full rounded-full bg-[#0071e3]"
                              style={{
                                width: `${Math.min(100, src.percentage)}%`,
                              }}
                            />
                          </div>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>

                <div className="apple-card p-6">
                  <p className="text-xs font-medium text-[#6e6e73]">
                    Distribusi Mode Kerja
                  </p>
                  <ul className="mt-3 space-y-2.5 text-sm">
                    {overview.work_mode_distribution.map((wm) => (
                      <li key={wm.work_mode}>
                        <div className="flex items-center justify-between text-xs">
                          <span className="font-medium text-[#1d1d1f]">
                            {wm.work_mode}
                          </span>
                          <span className="apple-tabular text-[#515154]">
                            {wm.percentage}% ({wm.job_count})
                          </span>
                        </div>
                        <div className="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-[#f0f0f3]">
                          <div
                            className="h-full rounded-full bg-[#0071e3]"
                            style={{ width: `${Math.min(100, wm.percentage)}%` }}
                          />
                        </div>
                      </li>
                    ))}
                  </ul>
                </div>

                <div className="apple-card p-6">
                  <p className="text-xs font-medium text-[#6e6e73]">
                    Top 5 Kota Indonesia
                  </p>
                  {overview.top_cities.length === 0 ? (
                    <p className="mt-3 text-sm text-[#515154]">
                      Belum ada data kota pada filter ini.
                    </p>
                  ) : (
                    <ul className="mt-3 divide-y divide-[#f0f0f3] text-sm">
                      {overview.top_cities.map((c) => (
                        <li
                          key={c.location}
                          className="flex items-center justify-between py-2 first:pt-0 last:pb-0"
                        >
                          <span className="font-medium text-[#1d1d1f]">
                            {c.location}
                          </span>
                          <span className="apple-tabular text-xs font-medium text-[#515154]">
                            {c.job_count} lowongan
                          </span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              </div>
            )}

            {/* Sample Job Postings Card */}
            {overview && (
              <div className="apple-card p-6 sm:p-8">
                <div className="flex flex-wrap items-end justify-between gap-3 border-b border-[#e8e8ed] pb-5">
                  <div>
                    <h3 className="text-lg font-semibold tracking-[-0.015em] text-[#1d1d1f]">
                      Contoh Lowongan Terkait ({sampleJobs.length})
                    </h3>
                    <p className="mt-0.5 text-sm text-[#6e6e73]">
                      Sampel lowongan terbaru untuk {roleLabel} sesuai filter
                      aktif beserta portal asalnya.
                    </p>
                  </div>
                </div>

                {sampleJobs.length === 0 ? (
                  <p className="mt-5 text-sm text-[#515154]">
                    Belum ada contoh lowongan pada kombinasi filter ini.
                  </p>
                ) : (
                  <div className="mt-6 grid grid-cols-1 gap-4 md:grid-cols-2">
                    {sampleJobs.map((job) => {
                      const visibleSkills = job.skills.slice(0, 4);
                      const remainingSkills = Math.max(
                        0,
                        job.skills.length - visibleSkills.length,
                      );
                      return (
                        <article
                          key={job.id}
                          className="flex flex-col justify-between rounded-2xl border border-[#e8e8ed] bg-[#f5f5f7] p-5 transition-colors hover:border-[#d2d2d7]"
                        >
                          <div>
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="rounded-full border border-[#d2d2d7] bg-white px-2.5 py-0.5 text-[11px] font-semibold text-[#1d1d1f]">
                                {job.origin_platform}
                              </span>
                              <span className="rounded-full bg-white px-2.5 py-0.5 text-[11px] font-medium text-[#515154]">
                                {LEVEL_BADGE_LABELS[job.experience_level] ??
                                  job.experience_level}
                              </span>
                              {job.work_mode !== "Unknown" && (
                                <span className="rounded-full bg-white px-2.5 py-0.5 text-[11px] font-medium text-[#515154]">
                                  {job.work_mode}
                                </span>
                              )}
                            </div>

                            <h4 className="mt-3 text-[15px] font-semibold leading-snug text-[#1d1d1f]">
                              {job.title}
                            </h4>
                            <p className="mt-1 text-xs text-[#515154]">
                              {job.company} · {job.location}
                              {job.posted_at
                                ? ` · ${formatJakartaDate(job.posted_at)}`
                                : ""}
                            </p>

                            {visibleSkills.length > 0 && (
                              <div className="mt-3 flex flex-wrap gap-1.5">
                                {visibleSkills.map((sk) => (
                                  <span
                                    key={sk}
                                    className="rounded-full bg-white px-2.5 py-0.5 text-[11px] font-medium text-[#515154]"
                                  >
                                    {sk}
                                  </span>
                                ))}
                                {remainingSkills > 0 && (
                                  <span className="px-1.5 py-0.5 text-[11px] text-[#6e6e73]">
                                    +{remainingSkills} lainnya
                                  </span>
                                )}
                              </div>
                            )}
                          </div>

                          <div className="mt-4 border-t border-[#e8e8ed] pt-3">
                            {job.source_url ? (
                              <a
                                href={job.source_url}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="inline-flex min-h-[36px] items-center text-xs font-medium text-[#0066cc] hover:underline"
                              >
                                Buka di {job.origin_platform} ›
                              </a>
                            ) : (
                              <span className="inline-flex min-h-[36px] items-center text-xs text-[#6e6e73]">
                                Tautan eksternal tidak tersedia
                              </span>
                            )}
                          </div>
                        </article>
                      );
                    })}
                  </div>
                )}
              </div>
            )}
          </div>
        </section>

        {/* 3. APPLE PRO CINEMA-BLACK SPOTLIGHT SECTION */}
        <section
          aria-labelledby="pro-spotlight-heading"
          className="bg-black px-4 py-20 text-[#f5f5f7] sm:px-6 sm:py-28"
        >
          <div className="mx-auto max-w-[1080px]">
            <div className="mx-auto max-w-[760px] text-center">
              <p className="text-sm font-semibold text-[#2997ff]">
                Skill Gap Analyzer & Role Compare
              </p>
              <h2
                id="pro-spotlight-heading"
                className="apple-display mt-3 text-[#f5f5f7]"
                style={{ fontSize: "clamp(34px, 4.8vw, 56px)" }}
              >
                Tahu persis apa yang kurang.{" "}
                <span className="text-[#a1a1a6]">
                  Sebelum mengirim lamaran.
                </span>
              </h2>
            </div>

            <div className="mt-12 grid grid-cols-1 gap-6 md:grid-cols-2">
              <div className="flex flex-col justify-between rounded-[24px] bg-[#1d1d1f] p-8">
                <div>
                  <p className="text-xs font-semibold uppercase tracking-wider text-[#2997ff]">
                    Weighted Match Score
                  </p>
                  <h3 className="mt-2 text-2xl font-semibold tracking-[-0.02em] text-[#f5f5f7]">
                    Hitung kecocokan terhadap Top 15 skill
                  </h3>
                  <p className="mt-3 text-sm leading-relaxed text-[#a1a1a6]">
                    Setiap skill dibobot berdasarkan frekuensi nyatanya di
                    lowongan aktif, sehingga kamu bisa memprioritaskan skill
                    yang paling berdampak lebih dulu.
                  </p>
                </div>
                <div className="mt-8">
                  <Link
                    href={`/analyzer?role=${encodeURIComponent(activeRole)}`}
                    className="inline-flex min-h-[44px] items-center text-sm font-medium text-[#2997ff] hover:underline"
                  >
                    Buka Skill Gap Analyzer ›
                  </Link>
                </div>
              </div>

              <div className="flex flex-col justify-between rounded-[24px] bg-[#1d1d1f] p-8">
                <div>
                  <p className="text-xs font-semibold uppercase tracking-wider text-[#2997ff]">
                    Role Comparison Matrix
                  </p>
                  <h3 className="mt-2 text-2xl font-semibold tracking-[-0.02em] text-[#f5f5f7]">
                    Bandingkan dua jalur karier sekaligus
                  </h3>
                  <p className="mt-3 text-sm leading-relaxed text-[#a1a1a6]">
                    Lihat skill irisan dan skill pembeda pada Top 20 antara dua
                    role, misalnya Data Analyst dan Data Scientist, lengkap
                    dengan filter level magang.
                  </p>
                </div>
                <div className="mt-8">
                  <Link
                    href={`/compare?role_a=${encodeURIComponent(activeRole)}`}
                    className="inline-flex min-h-[44px] items-center text-sm font-medium text-[#2997ff] hover:underline"
                  >
                    Buka Role Comparison Matrix ›
                  </Link>
                </div>
              </div>
            </div>

            <div className="mt-10 flex flex-col items-center justify-center gap-3 sm:flex-row">
              <Link href="/analyzer" className="apple-pill-primary w-full sm:w-auto">
                Mulai Hitung Match Score
              </Link>
              {!user && (
                <Link
                  href="/register"
                  className="inline-flex min-h-[44px] items-center px-5 text-sm font-medium text-[#2997ff] hover:underline"
                >
                  Buat akun untuk simpan progres ›
                </Link>
              )}
            </div>
          </div>
        </section>
      </main>

      <SiteFooter />
    </>
  );
}
