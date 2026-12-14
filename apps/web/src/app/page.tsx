export default function HomePage() {
  return (
    <main className="mx-auto flex min-h-screen max-w-2xl flex-col justify-center gap-4 px-6 py-16">
      <p className="text-xs font-medium uppercase tracking-wider text-neutral-500">
        SkillRadar Infrastructure Template
      </p>
      <h1 className="text-3xl font-semibold tracking-tight text-neutral-950">
        SkillRadar
      </h1>
      <p className="text-sm leading-relaxed text-neutral-600">
        Platform intelijen pasar magang dan kerja teknologi Indonesia. Proxy{" "}
        <code className="rounded bg-neutral-100 px-1.5 py-0.5 font-mono text-xs">
          /api/*
        </code>{" "}
        diteruskan ke Go API dengan header same-origin.
      </p>
      <div className="flex flex-wrap gap-3 pt-2 text-sm">
        <a
          href="/api/health/live"
          className="rounded-md border border-neutral-300 px-3 py-1.5 font-medium text-neutral-900 hover:bg-neutral-50"
        >
          /api/health/live
        </a>
        <a
          href="/api/health/ready"
          className="rounded-md border border-neutral-300 px-3 py-1.5 font-medium text-neutral-900 hover:bg-neutral-50"
        >
          /api/health/ready
        </a>
        <a
          href="/api/docs"
          className="rounded-md border border-neutral-300 px-3 py-1.5 font-medium text-neutral-900 hover:bg-neutral-50"
        >
          /api/docs
        </a>
      </div>
    </main>
  );
}
