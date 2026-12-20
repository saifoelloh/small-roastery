"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { ApiError, adminLogin } from "@/lib/api/admin";

const messages: Record<string, string> = {
  invalid_credentials: "Email atau password salah.",
  rate_limited: "Terlalu banyak percobaan. Coba lagi beberapa menit lagi.",
};

export function LoginForm() {
  const router = useRouter();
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
        err instanceof ApiError
          ? (messages[err.code] ?? "Gagal masuk. Coba lagi.")
          : "Tidak bisa terhubung ke server.",
      );
      setPending(false);
    }
  }

  return (
    <form method="post" onSubmit={onSubmit} className="w-full max-w-sm space-y-4 rounded-lg bg-white p-6 shadow">
      <h1 className="text-xl font-semibold text-zinc-900">Admin</h1>
      <label className="block text-sm text-zinc-700">
        Email
        <input
          name="email"
          type="email"
          required
          autoComplete="username"
          className="mt-1 w-full rounded border border-zinc-300 px-3 py-2"
        />
      </label>
      <label className="block text-sm text-zinc-700">
        Password
        <input
          name="password"
          type="password"
          required
          autoComplete="current-password"
          className="mt-1 w-full rounded border border-zinc-300 px-3 py-2"
        />
      </label>
      {error && (
        <p role="alert" className="text-sm text-red-600">
          {error}
        </p>
      )}
      <button
        type="submit"
        disabled={pending}
        className="w-full rounded bg-zinc-900 px-3 py-2 text-white disabled:opacity-50"
      >
        {pending ? "Masuk..." : "Masuk"}
      </button>
    </form>
  );
}
