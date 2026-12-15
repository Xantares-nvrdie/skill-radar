"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { apiClient, extractErrorMessage } from "@/lib/api-client";
import {
  EmptyState,
  ErrorFallback,
  formatJakartaDate,
} from "@/components/shared/StateBanners";

export default function HistoryPage() {
  const queryClient = useQueryClient();
  const [roleFilter, setRoleFilter] = useState("");
  const [offset, setOffset] = useState(0);
  const limit = 20;

  const rolesQuery = useQuery({
    queryKey: ["roles"],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/roles");
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data.data;
    },
  });

  const historyQuery = useQuery({
    queryKey: ["me", "history", roleFilter, offset],
    queryFn: async () => {
      const { data, error } = await apiClient.GET("/me/history", {
        params: {
          query: {
            role: roleFilter || undefined,
            limit,
            offset,
          },
        },
      });
      if (error || !data) throw new Error(extractErrorMessage(error));
      return data;
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async (id: number) => {
      const { error } = await apiClient.DELETE("/me/history/{id}", {
        params: { path: { id } },
      });
      if (error) throw new Error(extractErrorMessage(error));
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["me", "history"] });
    },
  });

  const items = useMemo(() => historyQuery.data?.data ?? [], [historyQuery.data]);
  const meta = historyQuery.data?.meta;

  const chartData = useMemo(() => {
    return [...items].reverse().map((item) => ({
      label: new Intl.DateTimeFormat("id-ID", {
        day: "2-digit",
        month: "short",
        timeZone: "Asia/Jakarta",
      }).format(new Date(item.created_at)),
      match_score: item.match_score,
      role: item.role.name,
    }));
  }, [items]);

  return (
    <div className="space-y-6">
      <div className="apple-card flex flex-wrap items-end justify-between gap-4 p-6 sm:p-8">
        <div>
          <h1 className="apple-display text-3xl text-[#1d1d1f]">
            Riwayat Analisis & Progres
          </h1>
          <p className="mt-1.5 max-w-[60ch] text-sm text-[#515154]">
            Maksimal 100 snapshot terbaru per akun. Skor dapat berubah karena
            pergeseran kebutuhan pasar pada tanggal pembaruan data, bukan hanya
            karena perubahan skill kamu.
          </p>
        </div>

        <div className="flex flex-wrap items-end gap-3">
          <div>
            <label
              htmlFor="history-role-filter"
              className="mb-1 block text-xs font-medium text-[#515154]"
            >
              Filter Role
            </label>
            <select
              id="history-role-filter"
              value={roleFilter}
              onChange={(e) => {
                setRoleFilter(e.target.value);
                setOffset(0);
              }}
              className="apple-input min-w-[200px]"
            >
              <option value="">Semua role</option>
              {(rolesQuery.data ?? []).map((r) => (
                <option key={r.slug} value={r.slug}>
                  {r.name}
                </option>
              ))}
            </select>
          </div>
          <Link href="/analyzer" className="apple-pill-primary">
            Analisis Baru
          </Link>
        </div>
      </div>

      {historyQuery.isError && (
        <ErrorFallback
          message={extractErrorMessage(historyQuery.error)}
          onRetry={() => void historyQuery.refetch()}
        />
      )}

      {historyQuery.isLoading ? (
        <div className="h-56 animate-pulse rounded-[24px] bg-white" />
      ) : items.length === 0 ? (
        <div className="apple-card p-8">
          <EmptyState
            title="Belum ada riwayat analisis"
            description="Jalankan Skill Gap Analyzer lalu klik Simpan ke Riwayat untuk melacak perkembangan Match Score kamu."
          />
        </div>
      ) : (
        <>
          {chartData.length >= 2 && (
            <section
              aria-labelledby="progress-chart-heading"
              className="apple-card p-6 sm:p-8"
            >
              <h2
                id="progress-chart-heading"
                className="text-base font-semibold text-[#1d1d1f]"
              >
                Tren Weighted Match Score (%)
              </h2>
              <div className="mt-4 h-[260px] w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart
                    data={chartData}
                    margin={{ top: 8, right: 16, left: 0, bottom: 4 }}
                  >
                    <CartesianGrid stroke="#f0f0f3" strokeDasharray="3 3" />
                    <XAxis
                      dataKey="label"
                      tick={{ fill: "#6e6e73", fontSize: 12 }}
                    />
                    <YAxis
                      domain={[0, 100]}
                      unit="%"
                      tick={{ fill: "#6e6e73", fontSize: 12 }}
                    />
                    <Tooltip
                      formatter={(val) => [`${String(val)}%`, "Match Score"]}
                      contentStyle={{
                        borderRadius: 12,
                        border: "1px solid #d2d2d7",
                        fontSize: 13,
                      }}
                    />
                    <Line
                      type="monotone"
                      dataKey="match_score"
                      stroke="#0071e3"
                      strokeWidth={2.5}
                      dot={{ r: 4, fill: "#0071e3" }}
                      isAnimationActive={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </section>
          )}

          <div className="apple-card overflow-x-auto p-6">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-[#e8e8ed] text-xs font-medium text-[#6e6e73]">
                  <th className="py-2.5 pr-4">Tanggal Analisis</th>
                  <th className="py-2.5 pr-4">Role</th>
                  <th className="py-2.5 pr-4 text-right">Match Score</th>
                  <th className="py-2.5 pr-4">Cocok / Kurang</th>
                  <th className="py-2.5 pr-4">Data Pasar Per</th>
                  <th className="py-2.5 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#f0f0f3]">
                {items.map((item) => (
                  <tr key={item.id}>
                    <td className="py-3 pr-4 text-[#1d1d1f]">
                      {formatJakartaDate(item.created_at)} WIB
                    </td>
                    <td className="py-3 pr-4 font-medium text-[#1d1d1f]">
                      {item.role.name}
                      {item.levels.length > 0 && (
                        <span className="ml-2 text-xs font-normal text-[#6e6e73]">
                          ({item.levels.join(", ")})
                        </span>
                      )}
                    </td>
                    <td className="apple-tabular py-3 pr-4 text-right font-semibold text-[#0066cc]">
                      {item.match_score.toFixed(2)}%
                    </td>
                    <td className="apple-tabular py-3 pr-4 text-[#515154]">
                      {item.matched_skills.length} cocok ·{" "}
                      {item.missing_priority_skills.length} kurang
                    </td>
                    <td className="py-3 pr-4 text-xs text-[#6e6e73]">
                      {formatJakartaDate(item.data_as_of)} WIB
                    </td>
                    <td className="py-3 text-right">
                      <button
                        type="button"
                        disabled={deleteMutation.isPending}
                        onClick={() => deleteMutation.mutate(item.id)}
                        className="min-h-[36px] rounded-full border border-[#c92a2a] px-3.5 text-xs font-medium text-[#c92a2a] hover:bg-[#fff5f5]"
                      >
                        Hapus
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {meta && meta.total > limit && (
            <div className="flex items-center justify-between">
              <p className="apple-tabular text-xs text-[#515154]">
                Menampilkan {offset + 1} sampai{" "}
                {Math.min(offset + items.length, meta.total)} dari {meta.total}{" "}
                snapshot
              </p>
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={offset === 0}
                  onClick={() => setOffset((o) => Math.max(0, o - limit))}
                  className="apple-pill-subtle"
                >
                  Sebelumnya
                </button>
                <button
                  type="button"
                  disabled={offset + limit >= meta.total}
                  onClick={() => setOffset((o) => o + limit)}
                  className="apple-pill-subtle"
                >
                  Berikutnya
                </button>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}
