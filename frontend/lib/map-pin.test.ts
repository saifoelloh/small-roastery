import { describe, expect, it } from "vitest";
import { MAP_DEFAULT, formatPoint, mapLink, toPoint } from "./map-pin";

describe("toPoint", () => {
  it("[SHP-10] rounds a chosen point to 5 decimals (about 1 m)", () => {
    expect(toPoint(-6.2297465, 106.8261234)).toEqual({ lat: -6.22975, lng: 106.82612 });
    expect(toPoint(-6.3, 106.81)).toEqual({ lat: -6.3, lng: 106.81 });
  });
  it("[SHP-10] accepts the edges of the valid range", () => {
    expect(toPoint(90, 180)).toEqual({ lat: 90, lng: 180 });
    expect(toPoint(-90, -180)).toEqual({ lat: -90, lng: -180 });
  });
  it("[SHP-10] rejects what the API would refuse instead of sending it", () => {
    expect(toPoint(90.00001, 0)).toBeNull();
    expect(toPoint(-90.00001, 0)).toBeNull();
    expect(toPoint(0, 180.00001)).toBeNull();
    expect(toPoint(0, -180.00001)).toBeNull();
    expect(toPoint(Number.NaN, 106)).toBeNull();
    expect(toPoint(-6, Number.POSITIVE_INFINITY)).toBeNull();
  });
});

describe("the default map centre", () => {
  it("[SHP-10] is a view, not a point: it has a zoom and is never what toPoint is asked to send", () => {
    expect(MAP_DEFAULT.zoom).toBeGreaterThan(0);
    expect(toPoint(MAP_DEFAULT.lat, MAP_DEFAULT.lng)).not.toBeNull();
  });
});

describe("formatPoint and mapLink", () => {
  it("[SHP-10] shows the stored point with a fixed 5 decimals, independent of locale", () => {
    expect(formatPoint({ lat: -6.3, lng: 106.81 })).toBe("-6.30000, 106.81000");
  });
  it("[SHP-10] links the exact point on OpenStreetMap", () => {
    const url = new URL(mapLink({ lat: -6.22975, lng: 106.82612 }));
    expect(url.origin).toBe("https://www.openstreetmap.org");
    expect(url.searchParams.get("mlat")).toBe("-6.22975");
    expect(url.searchParams.get("mlon")).toBe("106.82612");
    expect(url.hash).toBe("#map=17/-6.22975/106.82612");
  });
});
