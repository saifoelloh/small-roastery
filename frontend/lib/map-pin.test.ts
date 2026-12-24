import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import cities from "./cities.json";
import { MAP_DEFAULT, cityCentre, formatPoint, mapLink, nearCity, toPoint, type Cities } from "./map-pin";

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

describe("the delivery area of a pin", () => {
  const near = (city: string, lat: number, lng: number) => nearCity(cities as Cities, city, { lat, lng });
  it("[SHP-10] accepts a point in the city or just past its border, and refuses one far away", () => {
    expect(near("Jakarta Selatan", -6.2275, 106.854)).toBe(true);
    expect(near("Jakarta Selatan", -6.2, 106.95)).toBe(true);
    expect(near("Jakarta Selatan", -6.2, 106.97)).toBe(false);
    expect(near("Jakarta Selatan", -6.44, 106.8)).toBe(true);
    expect(near("Jakarta Selatan", -6.47, 106.8)).toBe(false);
    expect(near("Jakarta Selatan", -6.28, 106.66)).toBe(true);
    expect(near("Jakarta Selatan", -6.28, 106.63)).toBe(false);
    expect(near("Jakarta Selatan", -6.893, 107.614)).toBe(false);
    expect(near("Kota Jakarta Selatan", -6.893, 107.614)).toBe(false);
  });
  it("[SHP-10] counts both the city and the regency that share a name", () => {
    expect(near("Bogor", -6.75, 106.45)).toBe(true);
  });
  it("[SHP-10] never refuses when the city is unknown", () => {
    expect(near("Atlantis", -6.893, 107.614)).toBe(true);
    expect(cityCentre(cities as Cities, "Atlantis")).toBeNull();
  });
  it("[SHP-10] opens the map on the city, not the regency, of a shared name", () => {
    expect(cityCentre(cities as Cities, "Bandung")).toEqual({ lat: -6.911, lng: 107.61 });
  });
  it("[SHP-10] uses the same city table as the server", () => {
    expect(cities).toEqual(JSON.parse(readFileSync(new URL("../../backend/internal/shipping/cities.json", import.meta.url), "utf8")));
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
