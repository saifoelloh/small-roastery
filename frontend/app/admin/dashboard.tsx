"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { type Session, adminLogout, adminMe } from "@/lib/api/admin";

export function Dashboard() {
  const router = useRouter();
  const [session, setSession] = useState<Session | null>(null);

  useEffect(() => {
    adminMe().then((s) => (s ? setSession(s) : router.replace("/admin/login")));
  }, [router]);

  if (!session) return <p className="text-zinc-500">Memuat...</p>;

  async function logout() {
    await adminLogout(session!.csrf_token);
    router.replace("/admin/login");
  }

  return (
    <div className="mx-auto max-w-3xl space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-semibold text-zinc-900">Dashboard</h1>
        <div className="text-sm text-zinc-600">
          {session.admin.email}{" "}
          <button onClick={logout} className="ml-2 underline">
            Keluar
          </button>
        </div>
      </div>
      <p className="text-zinc-500">Produk, stok, dan pesanan menyusul.</p>
    </div>
  );
}
