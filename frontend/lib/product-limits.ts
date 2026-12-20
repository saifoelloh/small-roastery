/** Input limits for products and sizes; the API (openapi.yaml) and the database enforce the same numbers (CAT-13). */
export const limits = {
  name: 120,
  slug: 80,
  fact: 80, // origin, process, roast level
  notes: 200,
  recipe: 1000,
  description: 5000,
  restDays: 60,
  images: 8,
  weightG: 10000,
  priceIdr: 100_000_000,
} as const;
