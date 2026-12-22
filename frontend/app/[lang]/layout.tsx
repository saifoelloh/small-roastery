import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { AnnouncementBanner } from "@/components/announcement-banner";
import { SiteFooter, SiteHeader } from "@/components/site-header";
import { fontVariables } from "@/lib/fonts";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale, localePath, locales, ogLocale } from "@/lib/i18n";
import { OG_SIZE } from "@/lib/seo";
import { indexingAllowed, site, siteUrl } from "@/lib/site";
import "../globals.css";

export function generateStaticParams() {
  return locales.map((lang) => ({ lang }));
}

export async function generateMetadata({ params }: LayoutProps<"/[lang]">): Promise<Metadata> {
  const { lang } = await params;
  if (!hasLocale(lang)) return {};
  return {
    metadataBase: new URL(siteUrl()),
    title: { default: site.name, template: `%s | ${site.name}` },
    description: getDict(lang).site.description,
    openGraph: { siteName: site.name, locale: ogLocale[lang], type: "website", images: [{ url: localePath(lang, "/og"), ...OG_SIZE, alt: site.name }] },
    twitter: { card: "summary_large_image" },
    robots: indexingAllowed() ? undefined : { index: false, follow: false },
  };
}

export default async function LangLayout({ children, params }: LayoutProps<"/[lang]">) {
  const { lang } = await params;
  if (!hasLocale(lang)) notFound();
  const t = getDict(lang);
  return (
    <html lang={lang} className={`${fontVariables} h-full antialiased`}>
      <body className="flex min-h-full flex-col font-sans">
        <a href="#konten" className="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 focus:rounded-lg focus:bg-bean focus:px-4 focus:py-3 focus:text-cream">
          {t.common.skip}
        </a>
        <Suspense fallback={null}>
          <AnnouncementBanner lang={lang} />
        </Suspense>
        <SiteHeader lang={lang} />
        <div id="konten" tabIndex={-1} className="flex-1 outline-none">{children}</div>
        <SiteFooter lang={lang} />
      </body>
    </html>
  );
}
