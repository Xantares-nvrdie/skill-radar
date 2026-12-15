import Link from "next/link";

export function SiteFooter() {
  return (
    <footer className="mt-auto border-t border-[#d2d2d7]/70 bg-[#f5f5f7] px-4 py-8 sm:px-6">
      <div className="mx-auto max-w-[1080px] space-y-4 text-xs text-[#515154]">
        <p className="leading-relaxed">
          Data SkillRadar diolah dari lowongan publik teknologi Indonesia dalam
          jendela 90 hari aktif. Skor kecocokan dihitung dari bobot frekuensi
          Top 15 skill pada role yang dipilih.
        </p>
        <div className="flex flex-col items-start justify-between gap-3 border-t border-[#d2d2d7] pt-4 sm:flex-row sm:items-center">
          <p>Hak cipta © 2026 SkillRadar.</p>
          <nav
            aria-label="Tautan footer"
            className="flex flex-wrap items-center gap-x-4 gap-y-2"
          >
            <Link href="/" className="hover:text-[#1d1d1f] hover:underline">
              Dashboard
            </Link>
            <span aria-hidden="true" className="text-[#d2d2d7]">|</span>
            <Link href="/analyzer" className="hover:text-[#1d1d1f] hover:underline">
              Analyzer
            </Link>
            <span aria-hidden="true" className="text-[#d2d2d7]">|</span>
            <Link href="/compare" className="hover:text-[#1d1d1f] hover:underline">
              Compare
            </Link>
            <span aria-hidden="true" className="text-[#d2d2d7]">|</span>
            <Link href="/privacy" className="hover:text-[#1d1d1f] hover:underline">
              Kebijakan Privasi
            </Link>
          </nav>
        </div>
      </div>
    </footer>
  );
}
