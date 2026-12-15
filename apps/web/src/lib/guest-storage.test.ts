import { describe, expect, it } from "vitest";
import { dedupeSlugs, setsDiffer } from "./guest-storage";

describe("guest-storage helpers", () => {
  it("deduplicates, lowercases, and trims skill slugs preserving order", () => {
    expect(dedupeSlugs([" React ", "go", "REACT", "", 123, "sql"])).toEqual([
      "react",
      "go",
      "sql",
    ]);
  });

  it("detects whether two skill sets differ regardless of order", () => {
    expect(setsDiffer(["go", "sql"], ["SQL", "go"])).toBe(false);
    expect(setsDiffer(["go", "sql"], ["go", "react"])).toBe(true);
    expect(setsDiffer(["go"], ["go", "sql"])).toBe(true);
  });
});
