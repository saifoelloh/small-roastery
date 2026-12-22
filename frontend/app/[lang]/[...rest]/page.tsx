import { notFound } from "next/navigation";

/** Any unknown path under a language prefix renders the localized not-found page inside the shop layout. */
export default function UnknownPath() {
  notFound();
}
