"use client";

import { useRouter } from "next/navigation";
import { createContext, useContext, useEffect, useState } from "react";
import { type Session, adminMe } from "@/lib/api/admin";
import { useT } from "./i18n";

const SessionContext = createContext<Session | null>(null);

/** Loads the admin session once for the console and sends the visitor to the login page without one. */
export function SessionProvider({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const { t } = useT();
  const [session, setSession] = useState<Session | null>(null);
  useEffect(() => {
    adminMe().then((s) => (s ? setSession(s) : router.replace("/admin/login")));
  }, [router]);
  if (!session) return <p className="p-6 text-muted">{t.admin.loading}</p>;
  return <SessionContext value={session}>{children}</SessionContext>;
}

export function useAdminSession(): Session {
  const s = useContext(SessionContext);
  if (!s) throw new Error("useAdminSession must be used inside the admin console");
  return s;
}
