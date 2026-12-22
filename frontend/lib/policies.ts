/** Body of a published policy page; filled in by the owner when the page stops being a draft. */
export type PolicySection = { heading: string; paragraphs: string[] };

export const policyPages = ["returns", "terms", "privacy", "contact"] as const;
export type PolicyPage = (typeof policyPages)[number];

/** Set a page to false once its text in lib/i18n/{en,id}.ts is written by the owner; only then it is indexed and in the sitemap. */
export const policyDraft: Record<PolicyPage, boolean> = { returns: true, terms: true, privacy: true, contact: true };

export const publishedPolicies = (draft: Record<PolicyPage, boolean> = policyDraft): PolicyPage[] => policyPages.filter((p) => !draft[p]);
