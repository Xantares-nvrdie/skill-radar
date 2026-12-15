"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useAuthStore } from "@/features/auth/store";
import { apiClient } from "@/lib/api-client";

const PUBLIC_LINKS = [
  { href: "/", label: "Dashboard" },
  { href: "/analyzer", label: "Analyzer" },
  { href: "/compare", label: "Compare" },
  { href: "/privacy", label: "Privasi" },
];

const WORKSPACE_LINKS = [
  { href: "/profile", label: "Skill Saya" },
  { href: "/bookmarks", label: "Bookmark" },
  { href: "/history", label: "Riwayat" },
  { href: "/settings", label: "Pengaturan" },
];

function BrandMark() {
  return (
    <svg
      width="18"
      height="18"
      viewBox="0 0 20 20"
      fill="none"
      aria-hidden="true"
      className="shrink-0"
    >
      <circle cx="10" cy="10" r="8.25" stroke="currentColor" strokeWidth="1.75" />
      <path
        d="M10 10L15.4 4.6"
        stroke="#0071e3"
        strokeWidth="1.9"
        strokeLinecap="round"
      />
      <circle cx="10" cy="10" r="2.25" fill="#0071e3" />
    </svg>
  );
}

export function SiteHeader() {
  const pathname = usePathname();
  const router = useRouter();
  const queryClient = useQueryClient();
  const user = useAuthStore((s) => s.user);
  const clearSession = useAuthStore((s) => s.clearSession);
  const [menuOpen, setMenuOpen] = useState(false);

  useEffect(() => {
    if (!menuOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMenuOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [menuOpen]);

  const handleLogout = async () => {
    try {
      await apiClient.POST("/auth/logout");
    } finally {
      clearSession();
      queryClient.removeQueries({ queryKey: ["me"] });
      setMenuOpen(false);
      router.push("/");
    }
  };

  const navItems = user
    ? [
        ...PUBLIC_LINKS.slice(0, 3),
        ...WORKSPACE_LINKS,
      ]
    : PUBLIC_LINKS;

  return (
    <>
      <header className="apple-nav-glass sticky top-0 z-40">
        <div className="mx-auto flex h-12 max-w-[1080px] items-center justify-between gap-4 px-4 sm:px-6">
          <Link
            href="/"
            className="flex min-h-[44px] items-center gap-2 text-[15px] font-semibold tracking-[-0.02em] text-[#1d1d1f]"
          >
            <BrandMark />
            <span>SkillRadar</span>
          </Link>

          <nav
            aria-label="Navigasi utama"
            className="hidden items-center gap-6 md:flex"
          >
            {navItems.map((item) => {
              const active = pathname === item.href;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  className={`flex min-h-[44px] items-center text-[13px] transition-colors ${
                    active
                      ? "font-semibold text-[#1d1d1f]"
                      : "font-normal text-[#515154] hover:text-[#1d1d1f]"
                  }`}
                >
                  {item.label}
                </Link>
              );
            })}
          </nav>

          <div className="flex items-center gap-2">
            {user ? (
              <button
                type="button"
                onClick={() => void handleLogout()}
                className="hidden h-8 items-center rounded-full bg-[#e8e8ed] px-3.5 text-xs font-medium text-[#1d1d1f] transition-colors hover:bg-[#d2d2d7] md:inline-flex"
              >
                Keluar
              </button>
            ) : (
              <Link
                href="/login"
                className="hidden h-8 items-center rounded-full bg-[#0071e3] px-4 text-xs font-medium text-white transition-colors hover:bg-[#0066cc] md:inline-flex"
              >
                Masuk
              </Link>
            )}

            <button
              type="button"
              onClick={() => setMenuOpen((o) => !o)}
              aria-expanded={menuOpen}
              aria-controls="apple-mobile-nav"
              aria-label={menuOpen ? "Tutup menu" : "Buka menu"}
              className="inline-flex min-h-[44px] items-center px-2 text-sm font-medium text-[#0066cc] md:hidden"
            >
              {menuOpen ? "Tutup" : "Menu"}
            </button>
          </div>
        </div>
      </header>

      {menuOpen && (
        <div
          id="apple-mobile-nav"
          role="dialog"
          aria-modal="true"
          aria-label="Menu navigasi SkillRadar"
          className="fixed inset-0 z-50 flex flex-col bg-white px-6 py-5"
        >
          <div className="flex items-center justify-between border-b border-[#e8e8ed] pb-4">
            <span className="flex items-center gap-2 text-base font-semibold text-[#1d1d1f]">
              <BrandMark />
              SkillRadar
            </span>
            <button
              type="button"
              onClick={() => setMenuOpen(false)}
              className="min-h-[44px] px-3 text-sm font-medium text-[#0066cc]"
            >
              Tutup
            </button>
          </div>

          <nav className="mt-6 flex flex-col" aria-label="Menu mobile">
            {(user
              ? [...PUBLIC_LINKS.slice(0, 3), ...WORKSPACE_LINKS, PUBLIC_LINKS[3]!]
              : PUBLIC_LINKS
            ).map((item) => {
              const active = pathname === item.href;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={() => setMenuOpen(false)}
                  aria-current={active ? "page" : undefined}
                  className={`flex min-h-[52px] items-center border-b border-[#f0f0f3] text-[22px] font-semibold tracking-[-0.02em] ${
                    active ? "text-[#0066cc]" : "text-[#1d1d1f]"
                  }`}
                >
                  {item.label}
                </Link>
              );
            })}
          </nav>

          <div className="mt-auto flex flex-col gap-3 pt-6">
            {user ? (
              <>
                <p className="text-sm text-[#515154]">
                  Masuk sebagai{" "}
                  <strong className="text-[#1d1d1f]">{user.email}</strong>
                </p>
                <button
                  type="button"
                  onClick={() => void handleLogout()}
                  className="apple-pill-subtle w-full"
                >
                  Keluar dari Akun
                </button>
              </>
            ) : (
              <>
                <Link
                  href="/login"
                  onClick={() => setMenuOpen(false)}
                  className="apple-pill-primary w-full"
                >
                  Masuk ke Akun
                </Link>
                <Link
                  href="/register"
                  onClick={() => setMenuOpen(false)}
                  className="apple-pill-outline w-full"
                >
                  Buat Akun Baru
                </Link>
              </>
            )}
          </div>
        </div>
      )}
    </>
  );
}
