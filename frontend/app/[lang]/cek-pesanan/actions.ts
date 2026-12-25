"use server";

import { headers } from "next/headers";
import { redirect } from "next/navigation";
import { NoAnswer, fetchWithin } from "@/lib/api/fetch-within";
import { hasLocale, localePath } from "@/lib/i18n";
import { TOKEN_RE, buildLookupBody, classifyLookup, readLookup, validateLookup, type LookupState } from "@/lib/order";

/** Server-side so the form works without JavaScript; the API's rate limit sees the visitor's address, not this server's. */
export async function lookupAction(_prev: LookupState, form: FormData): Promise<LookupState> {
  const lang = String(form.get("lang") ?? "");
  const values = readLookup(form);
  const fields = validateLookup(values);
  if (Object.keys(fields).length > 0) return { values, fields };

  const forwarded = (await headers()).get("x-forwarded-for")?.split(",").at(-1)?.trim();
  let res: Response;
  try {
    res = await fetchWithin(new URL("/api/orders/lookup", process.env.API_ORIGIN ?? "http://127.0.0.1:8080"), {
      method: "POST",
      headers: { "Content-Type": "application/json", ...(forwarded ? { "X-Forwarded-For": forwarded } : {}) },
      body: JSON.stringify(buildLookupBody(values)),
      cache: "no-store",
    });
  } catch (err) {
    return { values, error: err instanceof NoAnswer ? "no_answer" : "unavailable" };
  }
  const outcome = classifyLookup(res.status);
  if (outcome !== "ok") return { values, error: outcome };
  const body = (await res.json().catch(() => null)) as { tracking_token?: string } | null;
  const token = body?.tracking_token;
  if (!token || !TOKEN_RE.test(token) || !hasLocale(lang)) return { values, error: "unavailable" };
  redirect(localePath(lang, `/order/${token}`));
}
