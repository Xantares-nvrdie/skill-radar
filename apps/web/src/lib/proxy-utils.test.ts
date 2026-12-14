import { describe, expect, it } from "vitest";
import {
  buildCspHeader,
  buildUpstreamUrl,
  primaryProxySecret,
  resolveForwardIp,
} from "./proxy-utils";

describe("proxy-utils", () => {
  it("picks the first non-empty proxy secret for rotation", () => {
    expect(primaryProxySecret("new-secret,old-secret")).toBe("new-secret");
    expect(primaryProxySecret(" , active , fallback ")).toBe("active");
    expect(primaryProxySecret(undefined)).toBe("");
  });

  it("builds upstream URL preserving path and query string", () => {
    const url = buildUpstreamUrl(
      "https://skillradar-api.onrender.com/",
      "/api/analytics/overview",
      "?role=swe&level=intern",
    );
    expect(url.toString()).toBe(
      "https://skillradar-api.onrender.com/api/analytics/overview?role=swe&level=intern",
    );
  });

  it("prefers Vercel ipAddress over x-real-ip and falls back to loopback", () => {
    expect(resolveForwardIp("203.0.113.5", "198.51.100.1")).toBe("203.0.113.5");
    expect(resolveForwardIp(undefined, "198.51.100.1")).toBe("198.51.100.1");
    expect(resolveForwardIp(undefined, null)).toBe("127.0.0.1");
  });

  it("produces strict CSP without unsafe-eval in production", () => {
    const prod = buildCspHeader("abc123", false);
    expect(prod).toContain("script-src 'self' 'nonce-abc123' 'strict-dynamic'");
    expect(prod).not.toContain("unsafe-eval");
    expect(prod).toContain("frame-ancestors 'none'");
  });
});
