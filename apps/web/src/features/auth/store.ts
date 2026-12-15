"use client";

import { create } from "zustand";
import type { components } from "@/types/api.gen";

export type UserProfile = components["schemas"]["UserProfile"];

export interface GuestSyncPrompt {
  guestSlugs: string[];
  savedSlugs: string[];
}

interface AuthState {
  accessToken: string | null;
  user: UserProfile | null;
  bootstrapping: boolean;
  guestSyncPrompt: GuestSyncPrompt | null;
  setSession: (token: string, user: UserProfile) => void;
  updateUser: (user: UserProfile) => void;
  clearSession: () => void;
  setBootstrapping: (value: boolean) => void;
  setGuestSyncPrompt: (prompt: GuestSyncPrompt | null) => void;
}

export const useAuthStore = create<AuthState>((set) => ({
  accessToken: null,
  user: null,
  bootstrapping: true,
  guestSyncPrompt: null,
  setSession: (accessToken, user) =>
    set({ accessToken, user, bootstrapping: false }),
  updateUser: (user) => set({ user }),
  clearSession: () =>
    set({
      accessToken: null,
      user: null,
      bootstrapping: false,
      guestSyncPrompt: null,
    }),
  setBootstrapping: (bootstrapping) => set({ bootstrapping }),
  setGuestSyncPrompt: (guestSyncPrompt) => set({ guestSyncPrompt }),
}));
