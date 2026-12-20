import type { Metadata } from "next";
import { Geist } from "next/font/google";
import "../globals.css";
import { AdminI18nProvider } from "./i18n";

const geistSans = Geist({ variable: "--font-geist-sans", subsets: ["latin"] });

// The console is client-rendered after login, so page titles stay in English.
export const metadata: Metadata = { title: { default: "Admin", template: "%s | Admin" }, robots: { index: false, follow: false } };

export default function AdminRootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${geistSans.variable} h-full antialiased`}>
      <body className="flex min-h-full flex-col font-sans">
        <AdminI18nProvider>{children}</AdminI18nProvider>
      </body>
    </html>
  );
}
