import { fetchAllProducts } from "@/lib/api/public";
import { buildLlmsTxt } from "@/lib/llms";
import { siteUrl } from "@/lib/site";

export async function GET() {
  const text = buildLlmsTxt(await fetchAllProducts(), siteUrl());
  return new Response(text, { headers: { "Content-Type": "text/plain; charset=utf-8" } });
}
