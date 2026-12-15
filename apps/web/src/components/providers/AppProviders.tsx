"use client";

import { useEffect, useState } from "react";
import { QueryClientProvider, useQueryClient } from "@tanstack/react-query";
import { makeQueryClient } from "@/lib/query-client";
import {
  apiClient,
  hasSessionIndicatorCookie,
  refreshSessionSingleFlight,
} from "@/lib/api-client";
import { useAuthStore } from "@/features/auth/store";
import { clearGuestSkills, dedupeSlugs } from "@/lib/guest-storage";

function AuthBootstrap() {
  useEffect(() => {
    if (!hasSessionIndicatorCookie()) {
      useAuthStore.getState().setBootstrapping(false);
      return;
    }
    void refreshSessionSingleFlight();
  }, []);

  return null;
}

function GuestSyncModal() {
  const prompt = useAuthStore((s) => s.guestSyncPrompt);
  const setPrompt = useAuthStore((s) => s.setGuestSyncPrompt);
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!prompt) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy) {
        clearGuestSkills();
        setPrompt(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [prompt, busy, setPrompt]);

  if (!prompt) return null;

  const applyChoice = async (mode: "merge" | "keep" | "replace") => {
    setBusy(true);
    try {
      if (mode === "merge") {
        const union = dedupeSlugs([...prompt.savedSlugs, ...prompt.guestSlugs]);
        await apiClient.PUT("/me/skills", { body: { skill_slugs: union } });
        await queryClient.invalidateQueries({ queryKey: ["me"] });
      } else if (mode === "replace") {
        await apiClient.PUT("/me/skills", {
          body: { skill_slugs: prompt.guestSlugs },
        });
        await queryClient.invalidateQueries({ queryKey: ["me"] });
      }
    } finally {
      clearGuestSkills();
      setPrompt(null);
      setBusy(false);
    }
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="guest-sync-title"
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-4 backdrop-blur-xs"
    >
      <div className="w-full max-w-lg rounded-[24px] bg-white p-7 shadow-2xl">
        <h2
          id="guest-sync-title"
          className="text-2xl font-semibold tracking-[-0.02em] text-[#1d1d1f]"
        >
          Sinkronkan daftar skill kamu?
        </h2>
        <p className="mt-2 text-sm text-[#515154]">
          Kamu memiliki {prompt.guestSlugs.length} skill di browser dan{" "}
          {prompt.savedSlugs.length} skill di profil akun. Pilih cara
          menyimpannya:
        </p>
        <div className="mt-6 flex flex-col gap-2.5 sm:flex-row">
          <button
            type="button"
            disabled={busy}
            onClick={() => void applyChoice("merge")}
            className="apple-pill-primary flex-1"
          >
            Gabungkan
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void applyChoice("keep")}
            className="apple-pill-subtle flex-1"
          >
            Profil tersimpan
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void applyChoice("replace")}
            className="apple-pill-outline flex-1"
          >
            Pakai browser
          </button>
        </div>
      </div>
    </div>
  );
}

export function AppProviders({ children }: { children: React.ReactNode }) {
  const [queryClient] = useState(() => makeQueryClient());

  return (
    <QueryClientProvider client={queryClient}>
      <AuthBootstrap />
      <GuestSyncModal />
      {children}
    </QueryClientProvider>
  );
}
