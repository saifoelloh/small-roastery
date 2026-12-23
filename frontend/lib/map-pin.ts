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
