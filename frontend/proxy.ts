import { NextRequest, NextResponse } from "next/server";
import { LANG_COOKIE, defaultLocale, hasLocale, localePath } from "./lib/i18n";

/** Sends shop URLs without a language prefix to the visitor's language (remembered choice, else English). */
export function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl;
  if (hasLocale(pathname.split("/")[1])) return;
  const saved = request.cookies.get(LANG_COOKIE)?.value;
  const url = request.nextUrl.clone();
  url.pathname = localePath(saved && hasLocale(saved) ? saved : defaultLocale, pathname);
  return NextResponse.redirect(url);
}

// Admin, API, uploads, Next internals, and anything with a file extension (robots.txt, sitemap.xml, ...) are not translated by path.
export const config = { matcher: ["/((?!admin(?:/|$)|api/|uploads/|_next/|.*\\..*).*)"] };
