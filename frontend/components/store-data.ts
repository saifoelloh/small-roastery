import { cache } from "react";
import { fetchPublicStore } from "@/lib/api/public";

/** One /api/store request per render, shared by the banner, the footer, and the contact page. */
export const getStore = cache(fetchPublicStore);
