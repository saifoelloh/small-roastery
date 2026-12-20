"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

/** Header link that marks itself as the current section (the path or anything below it). */
export function NavLink({ href, className, children }: { href: string; className: string; children: React.ReactNode }) {
  const pathname = usePathname();
  const current = pathname === href || pathname.startsWith(`${href}/`);
  return (
    <Link href={href} aria-current={current ? "page" : undefined} className={`${className} ${current ? "text-bean" : ""}`}>
      {children}
    </Link>
  );
}
