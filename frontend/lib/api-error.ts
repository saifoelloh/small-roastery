import { fmt, type Locale } from "./i18n";
import type { Dict } from "./i18n/dict";

export type ApiErrorText = Dict["admin"]["apiErrors"];

const n = "(-?\\d+)";
// Shapes of the API's English validation and conflict text (docs: openapi gives code "validation"/"conflict" and a free-text message, no field).
const PATTERNS: { re: RegExp; key: keyof ApiErrorText; vars: string[] }[] = [
  { re: /^(\S+) is required$/, key: "required", vars: ["field"] },
  { re: new RegExp(`^(\\S+) must be between ${n} and ${n}$`), key: "between", vars: ["field", "min", "max"] },
  { re: new RegExp(`^(\\S+) must be at most ${n} characters`), key: "atMost", vars: ["field", "max"] },
  { re: /^(\S+) is out of range$/, key: "outOfRange", vars: ["field"] },
  { re: /^(.+) must not contain control characters/, key: "control", vars: ["field"] },
  { re: new RegExp(`^roasted_g ${n} is above the batch green_g ${n}$`), key: "roastedAbove", vars: ["roasted", "green"] },
  { re: new RegExp(`^grams must be non-zero and within \\+-${n}$`), key: "grams", vars: ["max"] },
  { re: new RegExp(`^reason must be ${n} to ${n} characters`), key: "reasonLen", vars: ["min", "max"] },
  { re: /batch is (\w+), only PLANNED batches can be cancelled$/, key: "notPlannedCancel", vars: ["status"] },
  { re: /batch is (\w+), only PLANNED batches can be completed$/, key: "notPlannedComplete", vars: ["status"] },
  { re: /batch is no longer PLANNED$/, key: "noLongerPlanned", vars: [] },
  { re: new RegExp(`adjustment ${n} g would make stock negative \\(on hand ${n} g, available ${n} g\\)$`), key: "negativeStock", vars: ["grams", "onHand", "available"] },
  { re: new RegExp(`${n} g committed \\+ ${n} g > lot weight ${n} g$`), key: "lotExceeded", vars: ["committed", "planned", "lot"] },
  { re: new RegExp(`weight_g ${n} is below the ${n} g already committed to batches$`), key: "committedBelow", vars: ["weight", "committed"] },
  { re: new RegExp(`the lot has ${n} batch\\(es\\)$`), key: "lotHasBatches", vars: ["count"] },
  { re: /only ROASTED batches hold stock \(batch is (\w+)\)$/, key: "onlyRoasted", vars: ["status"] },
];

/**
 * The API answers admin mistakes in English only. English text is shown as sent; in another language the shapes
 * above are translated and anything else (a code or text this table does not know) is shown unchanged.
 */
export function localizeApiMessage(code: string, message: string, lang: Locale, t: ApiErrorText): string {
  if (lang === "en") return message;
  if (code === "not_found") return t.notFound;
  const text = message.replace(/^invalid input: /, "");
  for (const { re, key, vars } of PATTERNS) {
    const m = re.exec(text);
    if (!m) continue;
    const values = Object.fromEntries(vars.map((v, i) => [v, m[i + 1]]));
    return fmt(t[key], key === "control" ? { field: values.field.replace(" and ", " dan ") } : values);
  }
  return message;
}
