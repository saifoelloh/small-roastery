"use client";

import { LogIn } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { ApiError, adminLogin } from "@/lib/api/admin";
import { useT } from "../i18n";
import { LangToggle } from "../lang-toggle";

export function LoginForm() {
  const router = useRouter();
  const { t } = useT();
  const l = t.admin.login;
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    setPending(true);
    setError(null);
    try {
      await adminLogin(String(data.get("email")), String(data.get("password")));
      router.replace("/admin");
    } catch (err) {
      setError(
        err instanceof ApiError ? (err.code === "invalid_credentials" ? l.invalid : err.code === "rate_limited" ? l.rateLimited : l.failed) : l.offline,
      );
      setPending(false);
    }
  }

  return (
    <div className="w-full max-w-sm space-y-3">
      <form method="post" onSubmit={onSubmit} className="space-y-4 rounded-lg bg-white p-6 shadow">
        <h1 className="text-xl font-semibold text-bean">{l.title}</h1>
        <label className="block text-sm text-bean/80">
          {l.email}
          <input name="email" type="email" required autoComplete="username" autoCapitalize="none" spellCheck={false} enterKeyHint="next" className="mt-1 min-h-11 w-full rounded border border-sand px-3 py-2" />
        </label>
        <label className="block text-sm text-bean/80">
          {l.password}
          <input name="password" type="password" required autoComplete="current-password" enterKeyHint="go" className="mt-1 min-h-11 w-full rounded border border-sand px-3 py-2" />
        </label>
        {error && (
          <p role="alert" className="text-sm text-red-700">
            {error}
          </p>
        )}
        <button type="submit" disabled={pending} className="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded bg-bean px-3 py-2 text-white disabled:opacity-50">
          <LogIn aria-hidden size={18} />
          {pending ? l.pending : l.submit}
        </button>
      </form>
      <div className="flex justify-center">
        <LangToggle />
      </div>
    </div>
  );
}
