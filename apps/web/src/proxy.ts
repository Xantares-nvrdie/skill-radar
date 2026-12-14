import { ipAddress } from "@vercel/functions";
import { NextResponse, type NextRequest } from "next/server";
import {
  buildCspHeader,
  buildUpstreamUrl,
  primaryProxySecret,
  resolveForwardIp,
} from "@/lib/proxy-utils";

export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl;

  if (pathname.startsWith("/api/")) {
    const backendUrl = process.env.BACKEND_URL || "http://localhost:8080";
    const upstream = buildUpstreamUrl(backendUrl, pathname, search);

    const requestHeaders = new Headers(request.headers);
    const secret = primaryProxySecret(process.env.PROXY_SHARED_SECRETS);
    if (secret) {
      requestHeaders.set("X-Proxy-Secret", secret);
    } else {
      requestHeaders.delete("X-Proxy-Secret");
    }

    const clientIp = resolveForwardIp(
      ipAddress(request),
      request.headers.get("x-real-ip"),
    );
    requestHeaders.set("X-Client-IP", clientIp);

    return NextResponse.rewrite(upstream, {
      request: { headers: requestHeaders },
    });
  }

  const nonce = Buffer.from(crypto.randomUUID()).toString("base64");
  const csp = buildCspHeader(nonce, process.env.NODE_ENV !== "production");

  const requestHeaders = new Headers(request.headers);
  requestHeaders.set("x-nonce", nonce);
  requestHeaders.set("Content-Security-Policy", csp);

  const response = NextResponse.next({
    request: { headers: requestHeaders },
  });
  response.headers.set("Content-Security-Policy", csp);
  response.headers.set("X-Content-Type-Options", "nosniff");
  response.headers.set("Referrer-Policy", "strict-origin-when-cross-origin");
  return response;
}

export const config = {
  matcher: [
    "/api/:path*",
    "/((?!_next/static|_next/image|favicon.ico|robots.txt|sitemap.xml).*)",
  ],
};
