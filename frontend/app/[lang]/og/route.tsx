import { ImageResponse } from "next/og";
import { getDict } from "@/lib/i18n/dict";
import { hasLocale, locales } from "@/lib/i18n";
import { OG_SIZE } from "@/lib/seo";
import { site } from "@/lib/site";

export const generateStaticParams = () => locales.map((lang) => ({ lang }));

// Text-only placeholder card for pages without a photo; replace with the brand image when it exists.
export async function GET(_req: Request, { params }: RouteContext<"/[lang]/og">) {
  const { lang } = await params;
  if (!hasLocale(lang)) return new Response(null, { status: 404 });
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", flexDirection: "column", justifyContent: "center", padding: 96, background: "#faf6ef", color: "#2a1d16" }}>
        <div style={{ fontSize: 112, fontWeight: 700, lineHeight: 1.1 }}>{site.name}</div>
        <div style={{ marginTop: 32, width: 120, height: 6, background: "#a2552f" }} />
        <div style={{ marginTop: 32, fontSize: 44, color: "#7a6a5d" }}>{getDict(lang).site.tagline}</div>
      </div>
    ),
    OG_SIZE,
  );
}
