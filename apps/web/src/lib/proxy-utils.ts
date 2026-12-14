export function primaryProxySecret(raw: string | undefined): string {
  if (!raw) return "";
  for (const part of raw.split(",")) {
    const trimmed = part.trim();
    if (trimmed) return trimmed;
  }
  return "";
}

export function buildUpstreamUrl(
  backendUrl: string,
  pathname: string,
  search: string,
): URL {
  const base = backendUrl.replace(/\/+$/, "");
  return new URL(`${base}${pathname}${search}`);
}

export function resolveForwardIp(
  vercelIp: string | undefined,
  realIpHeader: string | null,
): string {
  const fromVercel = vercelIp?.trim();
  if (fromVercel) return fromVercel;

  const fromHeader = realIpHeader?.trim();
  if (fromHeader) return fromHeader;

  return "127.0.0.1";
}

export function buildCspHeader(nonce: string, isDev: boolean): string {
  const scriptSrc = isDev
    ? `'self' 'nonce-${nonce}' 'unsafe-eval'`
    : `'self' 'nonce-${nonce}' 'strict-dynamic'`;

  return [
    "default-src 'self'",
    `script-src ${scriptSrc}`,
    "style-src 'self' 'unsafe-inline'",
    "connect-src 'self'",
    "img-src 'self' data:",
    "font-src 'self'",
    "object-src 'none'",
    "base-uri 'self'",
    "frame-ancestors 'none'",
    "form-action 'self'",
  ].join("; ");
}
