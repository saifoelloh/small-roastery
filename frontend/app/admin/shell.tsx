"use client";

import { ExternalLink, LogOut, Menu, PanelLeftClose, PanelLeftOpen, X } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState } from "react";
import { adminLogout } from "@/lib/api/admin";
import { useT } from "./i18n";
import { LangToggle } from "./lang-toggle";
import { activeHref, navGroups } from "./nav";
import { useAdminSession } from "./session-context";

const STORAGE_KEY = "admin.sidebar";
const row = "flex min-h-11 items-center gap-3 rounded-lg px-3 text-sm";

/** Icon-only when collapsed: the label stays in the DOM for screen readers and as a tooltip. */
function Nav({ collapsed = false, onNavigate }: { collapsed?: boolean; onNavigate?: () => void }) {
  const { t } = useT();
  const active = activeHref(usePathname());
  return (
    <nav aria-label={t.admin.sidebar.label} className="space-y-4">
      {navGroups.map((g) => (
        <div key={g.key}>
          {g.key !== "root" &&
            (collapsed ? (
              <hr aria-hidden className="mx-3 mb-2 border-sand" />
            ) : (
              <p className="mb-1 px-3 text-xs font-medium uppercase tracking-wide text-muted">{t.admin.nav.groups[g.key]}</p>
            ))}
          <ul className="space-y-0.5">
            {g.items.map((i) => {
              const text = t.admin.nav[i.key];
              const Icon = i.icon;
              const align = collapsed ? "justify-center px-0" : "";
              return (
                <li key={i.key}>
                  {i.href ? (
                    <Link
                      href={i.href}
                      onClick={onNavigate}
                      title={collapsed ? text.label : undefined}
                      aria-current={active === i.href ? "page" : undefined}
                      className={`${row} ${align} ${active === i.href ? "bg-bean font-medium text-cream" : "text-bean hover:bg-sand/60"}`}
                    >
                      <Icon aria-hidden size={20} className="shrink-0" />
                      <span className={collapsed ? "sr-only" : ""}>{text.label}</span>
                    </Link>
                  ) : (
                    <span aria-disabled="true" title={`${text.hint} (${t.admin.sidebar.soon})`} className={`${row} ${align} text-muted`}>
                      <Icon aria-hidden size={20} className="shrink-0" />
                      <span className={collapsed ? "sr-only" : "flex-1"}>{text.label}</span>
                      {!collapsed && <span className="rounded-full bg-sand px-2 py-0.5 text-xs font-medium text-bean">{t.admin.sidebar.soon}</span>}
                    </span>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );
}

function Account({ collapsed = false }: { collapsed?: boolean }) {
  const router = useRouter();
  const { t } = useT();
  const session = useAdminSession();
  const s = t.admin.sidebar;
  async function logout() {
    await adminLogout(session.csrf_token);
    router.replace("/admin/login");
  }
  const align = collapsed ? "justify-center px-0" : "";
  return (
    <div className="space-y-1 border-t border-sand pt-3 text-sm">
      {!collapsed && <p className="truncate px-3 pb-1 text-muted" title={session.admin.email}>{session.admin.email}</p>}
      <LangToggle compact={collapsed} />
      <Link href="/en" title={collapsed ? s.viewShop : undefined} className={`${row} ${align} text-bean hover:bg-sand/60`}>
        <ExternalLink aria-hidden size={20} className="shrink-0" />
        <span className={collapsed ? "sr-only" : ""}>{s.viewShop}</span>
      </Link>
      <button type="button" onClick={logout} title={collapsed ? s.signOut : undefined} className={`${row} ${align} w-full text-left text-bean hover:bg-sand/60`}>
        <LogOut aria-hidden size={20} className="shrink-0" />
        <span className={collapsed ? "sr-only" : ""}>{s.signOut}</span>
      </button>
    </div>
  );
}

export function AdminShell({ children }: { children: React.ReactNode }) {
  const { t } = useT();
  const s = t.admin.sidebar;
  // Rendered only after the session loads in the browser, so reading localStorage here cannot mismatch the server HTML.
  const [collapsed, setCollapsed] = useState(() => typeof window !== "undefined" && localStorage.getItem(STORAGE_KEY) === "collapsed");
  const [open, setOpen] = useState(false);
  const toggle = () => {
    localStorage.setItem(STORAGE_KEY, collapsed ? "expanded" : "collapsed");
    setCollapsed(!collapsed);
  };
  const Toggle = collapsed ? PanelLeftOpen : PanelLeftClose;
  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <a href="#konten" className="sr-only focus:not-sr-only focus:fixed focus:left-3 focus:top-3 focus:z-50 focus:rounded-lg focus:bg-bean focus:px-4 focus:py-3 focus:text-cream">
        {t.common.skip}
      </a>
      <aside
        id="admin-sidebar"
        data-collapsed={collapsed}
        className={`hidden shrink-0 flex-col border-r border-sand bg-white p-3 transition-[width] duration-200 motion-reduce:transition-none md:sticky md:top-0 md:flex md:h-screen ${collapsed ? "w-[4.5rem]" : "w-64"}`}
      >
        {/* The menu scrolls on short windows; the account block stays pinned so sign out is always reachable. */}
        <div className="min-h-0 flex-1 space-y-5 overflow-y-auto">
          <div className={`flex items-center ${collapsed ? "flex-col gap-1" : "justify-between"}`}>
            <Link href="/admin" className={`flex min-h-11 items-center px-3 font-serif text-lg font-bold text-bean ${collapsed ? "sr-only focus:not-sr-only" : ""}`}>{s.label}</Link>
            <button type="button" onClick={toggle} aria-expanded={!collapsed} aria-controls="admin-sidebar" aria-label={collapsed ? s.expand : s.collapse} title={collapsed ? s.expand : s.collapse} className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg text-bean hover:bg-sand/60">
              <Toggle aria-hidden size={20} />
            </button>
          </div>
          <Nav collapsed={collapsed} />
        </div>
        <div className="shrink-0 pt-3">
          <Account collapsed={collapsed} />
        </div>
      </aside>

      <header className="sticky top-0 z-20 flex items-center justify-between border-b border-sand bg-white px-4 md:hidden">
        <Link href="/admin" className="inline-flex min-h-12 items-center font-serif text-lg font-bold text-bean">{s.label}</Link>
        <button type="button" onClick={() => setOpen((o) => !o)} aria-expanded={open} aria-controls="admin-menu" className="inline-flex min-h-11 items-center gap-2 rounded-lg border border-sand px-4 text-sm">
          {open ? <X aria-hidden size={18} /> : <Menu aria-hidden size={18} />}
          {open ? s.close : s.menu}
        </button>
      </header>
      {open && (
        <div id="admin-menu" className="space-y-6 border-b border-sand bg-white p-4 md:hidden">
          <Nav onNavigate={() => setOpen(false)} />
          <Account />
        </div>
      )}

      <main id="konten" tabIndex={-1} className="min-w-0 flex-1 bg-cream px-4 py-6 outline-none md:px-8">
        <div className="mx-auto max-w-4xl">{children}</div>
      </main>
    </div>
  );
}
