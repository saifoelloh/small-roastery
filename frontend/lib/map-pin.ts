export type Point = { lat: number; lng: number };

/** Where the map opens when the buyer has no pin yet. A view only: it is never sent as a coordinate (SHP-10). */
export const MAP_DEFAULT = { lat: -6.2, lng: 106.8167, zoom: 11 };

const round5 = (n: number) => Math.round(n * 1e5) / 1e5;

/** A point the order API accepts, rounded to about 1 m; null for anything out of range or not finite. */
export function toPoint(lat: number, lng: number): Point | null {
  if (!Number.isFinite(lat) || !Number.isFinite(lng) || Math.abs(lat) > 90 || Math.abs(lng) > 180) return null;
  return { lat: round5(lat), lng: round5(lng) };
}

export const formatPoint = (p: Point) => `${p.lat.toFixed(5)}, ${p.lng.toFixed(5)}`;

export const mapLink = (p: Point) => `https://www.openstreetmap.org/?mlat=${p.lat}&mlon=${p.lng}#map=17/${p.lat}/${p.lng}`;

/** cities.json: name to [centre lat, centre lng, min lat, min lng, max lat, max lng] boxes (scripts/dev/gen-cities.py). */
export type Cities = Record<string, number[][]>;
const BORDER_DEG = 0.09; // about 10 km, the same slack as the server
const boxesOf = (cities: Cities, city: string) => cities[city.trim().toLowerCase().replace(/^(kabupaten administrasi|kota administrasi|kabupaten|kota) /, "")];

/** Whether a point is in or close to the city; an unknown city is not refused (SHP-10). */
export function nearCity(cities: Cities, city: string, p: Point): boolean {
  const boxes = boxesOf(cities, city);
  return !boxes || boxes.some(([, , s, w, n, e]) => p.lat >= s - BORDER_DEG && p.lat <= n + BORDER_DEG && p.lng >= w - BORDER_DEG && p.lng <= e + BORDER_DEG);
}

export function cityCentre(cities: Cities, city: string): Point | null {
  const box = boxesOf(cities, city)?.[0];
  return box ? { lat: box[0], lng: box[1] } : null;
}
