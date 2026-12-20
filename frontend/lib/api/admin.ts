import type { components } from "./schema";

export type Session = components["schemas"]["Session"];

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

async function toError(res: Response): Promise<ApiError> {
  try {
    const body = (await res.json()) as components["schemas"]["Error"];
    return new ApiError(res.status, body.code, body.message);
  } catch {
    return new ApiError(res.status, "unknown", res.statusText || "request failed");
  }
}

export async function adminLogin(email: string, password: string): Promise<Session> {
  const res = await fetch("/api/admin/login", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password }),
  });
  if (!res.ok) throw await toError(res);
  return (await res.json()) as Session;
}

/** Returns null when there is no valid session. */
export async function adminMe(): Promise<Session | null> {
  const res = await fetch("/api/admin/me", { credentials: "same-origin" });
  if (res.status === 401) return null;
  if (!res.ok) throw await toError(res);
  return (await res.json()) as Session;
}

export async function adminLogout(csrfToken: string): Promise<void> {
  const res = await fetch("/api/admin/logout", {
    method: "POST",
    credentials: "same-origin",
    headers: { "X-CSRF-Token": csrfToken },
  });
  if (!res.ok && res.status !== 401) throw await toError(res);
}
