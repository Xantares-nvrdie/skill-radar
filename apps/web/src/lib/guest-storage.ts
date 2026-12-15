const STORAGE_KEY = "skillradar:guest";
const CURRENT_SCHEMA = 1;

export interface GuestSkillPayload {
  schema: 1;
  skill_slugs: string[];
  updated_at: string;
}

export function loadGuestSkills(): string[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as Partial<GuestSkillPayload>;
    if (
      parsed?.schema !== CURRENT_SCHEMA ||
      !Array.isArray(parsed.skill_slugs)
    ) {
      window.localStorage.removeItem(STORAGE_KEY);
      return [];
    }
    return dedupeSlugs(parsed.skill_slugs);
  } catch {
    try {
      window.localStorage.removeItem(STORAGE_KEY);
    } catch {
      // Ignore storage access restrictions.
    }
    return [];
  }
}

export function saveGuestSkills(slugs: string[]): void {
  if (typeof window === "undefined") return;
  try {
    const payload: GuestSkillPayload = {
      schema: CURRENT_SCHEMA,
      skill_slugs: dedupeSlugs(slugs),
      updated_at: new Date().toISOString(),
    };
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(payload));
  } catch {
    // Ignore quota or private-mode errors.
  }
}

export function clearGuestSkills(): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.removeItem(STORAGE_KEY);
  } catch {
    // Ignore storage access restrictions.
  }
}

export function removeIgnoredGuestSkills(ignored: string[]): string[] {
  if (ignored.length === 0) return loadGuestSkills();
  const drop = new Set(ignored.map((s) => s.toLowerCase()));
  const next = loadGuestSkills().filter((s) => !drop.has(s.toLowerCase()));
  saveGuestSkills(next);
  return next;
}

export function dedupeSlugs(slugs: unknown[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const item of slugs) {
    if (typeof item !== "string") continue;
    const clean = item.trim().toLowerCase();
    if (clean && !seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  }
  return out;
}

export function setsDiffer(a: string[], b: string[]): boolean {
  const setA = new Set(dedupeSlugs(a));
  const setB = new Set(dedupeSlugs(b));
  if (setA.size !== setB.size) return true;
  for (const x of setA) {
    if (!setB.has(x)) return true;
  }
  return false;
}
