"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { apiClient, extractErrorMessage } from "@/lib/api-client";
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

const LEVEL_OPTIONS = [
  { value: "", label: "Semua Level" },
  { value: "intern,entry", label: "Magang & Entry" },
  { value: "intern", label: "Khusus Magang" },
  { value: "mid,senior", label: "Mid & Senior" },
];

export function CompareClient() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  const rolesQuery = useQuery({
    queryKey: ["roles"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/roles");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
  });

  const roles = useMemo(() => rolesQuery.data ?? [], [rolesQuery.data]);
  const roleA =
    searchParams.get("role_a")?.trim().toLowerCase() || "data-analyst";
  const roleB = useMemo(() => {
    const raw =
      searchParams.get("role_b")?.trim().toLowerCase() || "data-scientist";
    if (raw !== roleA) return raw;
    return roles.find((r) => r.slug !== roleA)?.slug ?? "swe";
  }, [searchParams, roleA, roles]);

  const levelParam = searchParams.get("level")?.trim().toLowerCase() || "";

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

  const sameRole = roleA === roleB;

  const compareQuery = useQuery({
    queryKey: ["compare", roleA, roleB, levelParam],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/analytics/compare", {
        params: {
          query: {
            role_a: roleA,
            role_b: roleB,
            level: levelParam || undefined,
          },
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
    enabled: Boolean(roleA && roleB && !sameRole),
  });

  const data = compareQuery.data?.data;
  const meta = compareQuery.data?.meta;

  return (
    <>
      <SiteHeader />

      <main id="main-content" className="flex-1">
        <section className="bg-white px-4 pt-12 pb-10 sm:px-6 sm:pt-16">
          <div className="mx-auto max-w-[1080px]">
            <p className="text-xs font-semibold uppercase tracking-wider text-[#0066cc]">
              Role Comparison Matrix
            </p>
            <h1
              className="apple-display mt-2 text-[#1d1d1f]"
              style={{ fontSize: "clamp(34px, 4.4vw, 54px)" }}
            >
              Bandingkan dua role.{" "}
              <span className="text-[#6e6e73]">Lihat irisan dan bedanya.</span>
            </h1>

            <div className="mt-7 grid grid-cols-1 gap-4 sm:grid-cols-3">
              <div>
                <label
                  htmlFor="compare-role-a"
                  className="mb-1.5 block text-xs font-medium text-[#515154]"
                >
                  Role A
                </label>
                <select
                  id="compare-role-a"
                  value={roleA}
                  onChange={(e) => updateParams({ role_a: e.target.value })}
                  className="apple-input"
                >
                  {roles.map((r) => (
                    <option key={r.slug} value={r.slug}>
                      {r.name}
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label
                  htmlFor="compare-role-b"
                  className="mb-1.5 block text-xs font-medium text-[#515154]"
                >
                  Role B
                </label>
                <select
                  id="compare-role-b"
                  value={roleB}
                  onChange={(e) => updateParams({ role_b: e.target.value })}
                  className="apple-input"
                >
                  {roles.map((r) => (
                    <option key={r.slug} value={r.slug}>
                      {r.name}
                    </option>
                  ))}
                </select>
              </div>

              <div>
                <label
                  htmlFor="compare-level"
                  className="mb-1.5 block text-xs font-medium text-[#515154]"
                >
                  Filter Level
                </label>
                <select
                  id="compare-level"
                  value={levelParam}
                  onChange={(e) =>
                    updateParams({ level: e.target.value || undefined })
                  }
                  className="apple-input"
                >
                  {LEVEL_OPTIONS.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {sameRole && (
              <p
                role="alert"
                className="mt-4 rounded-2xl border border-[#c92a2a]/30 bg-[#fff5f5] px-4 py-3 text-sm text-[#c92a2a]"
              >
                Pilih dua role yang berbeda untuk membandingkan kebutuhan skill.
              </p>
            )}
          </div>
        </section>

        <section className="bg-[#f5f5f7] px-4 py-12 sm:px-6 sm:py-16">
          <div className="mx-auto max-w-[1080px] space-y-8">
            <ColdStartNotice isLoading={compareQuery.isLoading} />
            {meta?.data_stale && <StaleDataBanner dataAsOf={meta.data_as_of} />}

            {compareQuery.isError && (
              <ErrorFallback
                message={extractErrorMessage(compareQuery.error)}
                onRetry={() => void compareQuery.refetch()}
              />
            )}

            {compareQuery.isLoading && (
              <div className="space-y-4">
                {Array.from({ length: 4 }).map((_, i) => (
                  <div
                    key={i}
                    className="h-16 animate-pulse rounded-2xl bg-white"
                  />
                ))}
              </div>
            )}

            {data && (
              <>
                <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
                  <div className="apple-card p-6">
                    <p className="text-xs font-semibold uppercase tracking-wider text-[#0066cc]">
                      Role A
                    </p>
                    <p className="mt-1 text-2xl font-semibold text-[#1d1d1f]">
                      {data.role_a.name}
                    </p>
                    <p className="apple-tabular mt-1 text-sm text-[#515154]">
                      {data.role_a.total_jobs_analyzed.toLocaleString("id-ID")}{" "}
                      lowongan teranalisis
                    </p>
                    {data.role_a.low_sample_warning && (
                      <div className="mt-3">
                        <LowSampleBanner
                          count={data.role_a.total_jobs_analyzed}
                        />
                      </div>
                    )}
                  </div>

                  <div className="apple-card p-6">
                    <p className="text-xs font-semibold uppercase tracking-wider text-[#6e6e73]">
                      Role B
                    </p>
                    <p className="mt-1 text-2xl font-semibold text-[#1d1d1f]">
                      {data.role_b.name}
                    </p>
                    <p className="apple-tabular mt-1 text-sm text-[#515154]">
                      {data.role_b.total_jobs_analyzed.toLocaleString("id-ID")}{" "}
                      lowongan teranalisis
                    </p>
                    {data.role_b.low_sample_warning && (
                      <div className="mt-3">
                        <LowSampleBanner
                          count={data.role_b.total_jobs_analyzed}
                        />
                      </div>
                    )}
                  </div>
                </div>

                <div className="apple-card p-6 sm:p-8">
                  <h2 className="text-xl font-semibold tracking-[-0.02em] text-[#1d1d1f]">
                    Skill Bersama ({data.shared_skills.length})
                  </h2>
                  <p className="mt-1 text-sm text-[#6e6e73]">
                    Muncul di Top {data.top_n} kedua role · data per{" "}
                    {formatJakartaDate(meta?.data_as_of)} WIB.
                  </p>

                  {data.shared_skills.length === 0 ? (
                    <div className="mt-5">
                      <EmptyState
                        title="Tidak ada skill irisan pada Top 20"
                        description="Kedua role memiliki kebutuhan skill utama yang berbeda pada filter ini."
                      />
                    </div>
                  ) : (
                    <div className="mt-5 overflow-x-auto">
                      <table className="w-full border-collapse text-left text-sm">
                        <thead>
                          <tr className="border-b border-[#e8e8ed] text-xs font-medium text-[#6e6e73]">
                            <th className="py-2.5 pr-4">Skill</th>
                            <th className="py-2.5 pr-4">Kategori</th>
                            <th className="py-2.5 pr-4 text-right">
                              {data.role_a.name}
                            </th>
                            <th className="py-2.5 text-right">
                              {data.role_b.name}
                            </th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-[#f0f0f3]">
                          {data.shared_skills.map((s) => (
                            <tr key={s.skill_slug}>
                              <td className="py-3 pr-4 font-medium text-[#1d1d1f]">
                                {s.skill_name}
                              </td>
                              <td className="py-3 pr-4 text-[#515154]">
                                {s.category}
                              </td>
                              <td className="apple-tabular py-3 pr-4 text-right font-semibold text-[#0066cc]">
                                {s.demand_percentage_a}%
                              </td>
                              <td className="apple-tabular py-3 text-right font-semibold text-[#1d1d1f]">
                                {s.demand_percentage_b}%
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  )}
                </div>

                <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
                  <div className="apple-card p-6">
                    <h2 className="text-lg font-semibold text-[#1d1d1f]">
                      Dominan di {data.role_a.name} (
                      {data.unique_to_role_a.length})
                    </h2>
                    <p className="mt-1 text-xs text-[#6e6e73]">
                      Masuk Top {data.top_n} {data.role_a.name}, di luar Top{" "}
                      {data.top_n} {data.role_b.name} (bukan berarti 0%).
                    </p>
                    <ul className="mt-4 divide-y divide-[#f0f0f3]">
                      {data.unique_to_role_a.map((s) => (
                        <li
                          key={s.skill_slug}
                          className="flex items-center justify-between py-2.5 text-sm"
                        >
                          <span className="font-medium text-[#1d1d1f]">
                            {s.skill_name}
                          </span>
                          <span className="apple-tabular text-xs text-[#515154]">
                            <strong className="text-[#0066cc]">
                              {s.demand_percentage_a}%
                            </strong>{" "}
                            vs {s.demand_percentage_b}%
                          </span>
                        </li>
                      ))}
                    </ul>
                  </div>

                  <div className="apple-card p-6">
                    <h2 className="text-lg font-semibold text-[#1d1d1f]">
                      Dominan di {data.role_b.name} (
                      {data.unique_to_role_b.length})
                    </h2>
                    <p className="mt-1 text-xs text-[#6e6e73]">
                      Masuk Top {data.top_n} {data.role_b.name}, di luar Top{" "}
                      {data.top_n} {data.role_a.name} (bukan berarti 0%).
                    </p>
                    <ul className="mt-4 divide-y divide-[#f0f0f3]">
                      {data.unique_to_role_b.map((s) => (
                        <li
                          key={s.skill_slug}
                          className="flex items-center justify-between py-2.5 text-sm"
                        >
                          <span className="font-medium text-[#1d1d1f]">
                            {s.skill_name}
                          </span>
                          <span className="apple-tabular text-xs text-[#515154]">
                            <strong className="text-[#1d1d1f]">
                              {s.demand_percentage_b}%
                            </strong>{" "}
                            vs {s.demand_percentage_a}%
                          </span>
                        </li>
                      ))}
                    </ul>
                  </div>
                </div>
              </>
            )}
          </div>
        </section>
      </main>

      <SiteFooter />
    </>
  );
}
