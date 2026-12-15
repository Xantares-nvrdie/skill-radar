"use client";

import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "@/types/api.gen";
import { useAuthStore } from "@/features/auth/store";
import {
  clearGuestSkills,
  loadGuestSkills,
  setsDiffer,
} from "@/lib/guest-storage";

export type ApiErrorResponse = components["schemas"]["ErrorResponse"];
export type AuthSessionResponse = components["schemas"]["AuthSessionResponse"];

export function hasSessionIndicatorCookie(): boolean {
  if (typeof document === "undefined") return false;
  return document.cookie
    .split(";")
    .some((part) => part.trim() === "sr_session=1");
}

let inFlightRefresh: Promise<string | null> | null = null;

async function executeRefreshRequest(): Promise<{
  ok: boolean;
  code?: string;
  token?: string;
  user?: components["schemas"]["UserProfile"];
}> {
  const res = await fetch("/api/auth/refresh", {
    method: "POST",
    credentials: "include",
    headers: { Accept: "application/json" },
  });

  if (res.ok) {
    const body = (await res.json()) as AuthSessionResponse;
    return {
      ok: true,
      token: body.data.access_token,
      user: body.data.user,
    };
  }

  try {
    const errBody = (await res.json()) as ApiErrorResponse;
    return { ok: false, code: errBody?.error?.code };
  } catch {
    return { ok: false };
  }
}

async function performRefreshLocked(): Promise<string | null> {
  const run = async (): Promise<string | null> => {
    let attempt = await executeRefreshRequest();
    // SRS §9.4: Retry once on benign multi-tab race (TOKEN_ROTATED).
    if (!attempt.ok && attempt.code === "TOKEN_ROTATED") {
      attempt = await executeRefreshRequest();
    }
    if (attempt.ok && attempt.token && attempt.user) {
      useAuthStore.getState().setSession(attempt.token, attempt.user);
      return attempt.token;
    }
    useAuthStore.getState().clearSession();
    return null;
  };

  if (typeof navigator !== "undefined" && navigator.locks?.request) {
    return navigator.locks.request("sr-refresh", run);
  }
  return run();
}

export function refreshSessionSingleFlight(): Promise<string | null> {
  if (!inFlightRefresh) {
    inFlightRefresh = performRefreshLocked().finally(() => {
      inFlightRefresh = null;
    });
  }
  return inFlightRefresh;
}

const retryTracker = new WeakSet<Request>();

const authMiddleware: Middleware = {
  async onRequest({ request }) {
    const token = useAuthStore.getState().accessToken;
    if (token && !request.headers.has("Authorization")) {
      request.headers.set("Authorization", `Bearer ${token}`);
    }
    return request;
  },

  async onResponse({ request, response }) {
    if (response.status !== 401) return response;

    const url = new URL(request.url, "http://localhost");
    // Never refresh in response to /api/auth/* failures (prevents loops).
    if (url.pathname.startsWith("/api/auth/")) {
      return response;
    }
    if (retryTracker.has(request)) {
      useAuthStore.getState().clearSession();
      return response;
    }

    let errorCode: string | undefined;
    try {
      const cloned = response.clone();
      const body = (await cloned.json()) as ApiErrorResponse;
      errorCode = body?.error?.code;
    } catch {
      return response;
    }

    if (errorCode !== "TOKEN_EXPIRED") {
      if (url.pathname === "/api/me" || url.pathname.startsWith("/api/me/")) {
        useAuthStore.getState().clearSession();
      }
      return response;
    }

    const freshToken = await refreshSessionSingleFlight();
    if (!freshToken) {
      return response;
    }

    const retried = new Request(request, {
      headers: new Headers(request.headers),
    });
    retried.headers.set("Authorization", `Bearer ${freshToken}`);
    retryTracker.add(retried);
    return fetch(retried);
  },
};

export const apiClient = createClient<paths>({
  baseUrl: "/api",
  credentials: "include",
});

apiClient.use(authMiddleware);

export function extractErrorMessage(
  err: unknown,
  fallback = "Terjadi kesalahan saat memproses permintaan.",
): string {
  if (err && typeof err === "object" && "error" in err) {
    const body = err as ApiErrorResponse;
    if (body.error?.details && body.error.details.length > 0) {
      const first = body.error.details[0];
      if (first) return `${first.field}: ${first.message}`;
    }
    if (body.error?.message) return body.error.message;
  }
  if (err instanceof Error && err.message) return err.message;
  return fallback;
}

/**
 * FR-32: After login or register, reconcile guest localStorage skills with saved profile.
 */
export async function reconcileGuestSkillsAfterAuth(): Promise<void> {
  const guestSlugs = loadGuestSkills();
  if (guestSlugs.length === 0) return;

  const { data } = await apiClient.GET("/me");
  if (!data) return;

  const savedSlugs = data.data.skills.map((s) => s.slug);
  if (savedSlugs.length === 0) {
    await apiClient.PUT("/me/skills", {
      body: { skill_slugs: guestSlugs },
    });
    clearGuestSkills();
    return;
  }

  if (!setsDiffer(guestSlugs, savedSlugs)) {
    clearGuestSkills();
    return;
  }

  useAuthStore.getState().setGuestSyncPrompt({
    guestSlugs,
    savedSlugs,
  });
}
