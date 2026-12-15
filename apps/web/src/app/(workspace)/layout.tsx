"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect } from "react";
import { useAuthStore } from "@/features/auth/store";
import { SiteHeader } from "@/components/layout/SiteHeader";
import { SiteFooter } from "@/components/layout/SiteFooter";

const WORKSPACE_TABS = [
  { href: "/profile", label: "Skill Saya" },
  { href: "/bookmarks", label: "Bookmark Role" },
  { href: "/history", label: "Riwayat Analisis" },
  { href: "/settings", label: "Pengaturan" },
];

export default function WorkspaceLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const user = useAuthStore((s) => s.user);
  const bootstrapping = useAuthStore((s) => s.bootstrapping);

  useEffect(() => {
    if (!bootstrapping && !user) {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [bootstrapping, user, pathname, router]);

  if (bootstrapping || !user) {
    return (
      <>
        <SiteHeader />
        <main id="main-content" className="flex-1 bg-[#f5f5f7] px-4 py-14 sm:px-6">
          <div className="mx-auto max-w-[1080px] space-y-4">
            <div className="h-9 w-56 animate-pulse rounded-xl bg-[#e8e8ed]" />
            <div className="h-4 w-80 animate-pulse rounded-lg bg-[#e8e8ed]" />
            <div className="mt-8 h-52 w-full animate-pulse rounded-[24px] bg-white" />
          </div>
        </main>
        <SiteFooter />
      </>
    );
  }

  return (
    <>
      <SiteHeader />
      <div className="border-b border-[#e8e8ed] bg-white">
        <nav
          aria-label="Navigasi workspace"
          className="mx-auto flex max-w-[1080px] flex-wrap gap-2 px-4 py-3 sm:px-6"
        >
          {WORKSPACE_TABS.map((tab) => {
            const active = pathname === tab.href;
            return (
              <Link
                key={tab.href}
                href={tab.href}
                aria-current={active ? "page" : undefined}
                className={`inline-flex min-h-[38px] items-center rounded-full px-4 text-sm font-medium transition-colors ${
                  active
                    ? "bg-[#1d1d1f] text-white"
                    : "bg-[#f5f5f7] text-[#515154] hover:text-[#1d1d1f]"
                }`}
              >
                {tab.label}
              </Link>
            );
          })}
        </nav>
      </div>
      <main id="main-content" className="flex-1 bg-[#f5f5f7] px-4 py-10 sm:px-6">
        <div className="mx-auto max-w-[1080px]">{children}</div>
      </main>
      <SiteFooter />
    </>
  );
}
