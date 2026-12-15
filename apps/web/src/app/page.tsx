import { Suspense } from "react";
import { DashboardClient } from "@/features/analytics/DashboardClient";

export default function HomePage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-white text-sm text-[#525763]">
          Memuat SkillRadar...
        </div>
      }
    >
      <DashboardClient />
    </Suspense>
  );
}
