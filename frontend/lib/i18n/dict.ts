import { type Locale } from "./index";
import { en, type Dict } from "./en";
import { id } from "./id";

const dicts: Record<Locale, Dict> = { en, id };

export const getDict = (lang: Locale): Dict => dicts[lang];
export type { Dict };
