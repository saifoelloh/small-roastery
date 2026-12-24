"use client";

import * as L from "leaflet";
import "leaflet/dist/leaflet.css";
import { useCallback, useEffect, useRef } from "react";
import type { Dict } from "@/lib/i18n/dict";
import { MAP_DEFAULT, toPoint, type Point } from "@/lib/map-pin";

const TILES = "https://tile.openstreetmap.org/{z}/{x}/{y}.png";
const ATTRIBUTION = '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">OpenStreetMap</a> contributors';
const PIN_ZOOM = 16;
const btn = "inline-flex min-h-11 items-center rounded-lg border border-sand bg-white px-4 text-sm font-medium text-bean hover:border-bean";

const icon = L.divIcon({
  className: "",
  iconSize: [44, 44],
  iconAnchor: [22, 22],
  html: '<span class="flex size-11 items-center justify-center"><span class="size-5 rounded-full border-[3px] border-white bg-clay shadow-md"></span></span>',
});

/** Leaflet map with a draggable pin. The opening view is not a pin: onPick fires only for a point the buyer chose. */
export default function PinMap({ t, pin, far, centre, onPick }: { t: Dict["checkout"]; pin: Point | null; far: boolean; centre: Point | null; onPick: (p: Point) => void }) {
  const el = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const marker = useRef<L.Marker | null>(null);
  const pick = useRef(onPick);
  const own = useRef("");
  const first = useRef(pin);
  const lat = pin?.lat;
  const lng = pin?.lng;

  useEffect(() => {
    pick.current = onPick;
  });

  const report = useCallback((at: L.LatLng) => {
    const w = at.wrap();
    const p = toPoint(w.lat, w.lng);
    if (!p) return;
    own.current = `${p.lat},${p.lng}`;
    pick.current(p);
  }, []);

  useEffect(() => {
    const start = first.current;
    const m = L.map(el.current!).setView(start ? [start.lat, start.lng] : [MAP_DEFAULT.lat, MAP_DEFAULT.lng], start ? PIN_ZOOM : MAP_DEFAULT.zoom);
    L.tileLayer(TILES, { maxZoom: 19, attribution: ATTRIBUTION }).addTo(m);
    m.attributionControl.setPrefix(false);
    m.on("click", (e) => report(e.latlng));
    map.current = m;
    return () => {
      m.remove();
      map.current = null;
      marker.current = null;
    };
  }, [report]);

  useEffect(() => {
    const m = map.current;
    if (!m) return;
    if (lat === undefined || lng === undefined) {
      marker.current?.remove();
      marker.current = null;
      return;
    }
    const at = L.latLng(lat, lng);
    if (marker.current) marker.current.setLatLng(at);
    else marker.current = L.marker(at, { icon, draggable: true, keyboard: false }).on("dragend", (e) => report((e.target as L.Marker).getLatLng())).addTo(m);
    // A point that did not come from the map itself (the location button) is brought into view.
    if (own.current !== `${lat},${lng}`) m.setView(at, Math.max(m.getZoom(), PIN_ZOOM));
  }, [lat, lng, report]);

  // Without a usable pin the view follows the chosen area's city; it is still not a point (SHP-10).
  const centreLat = centre?.lat;
  const centreLng = centre?.lng;
  useEffect(() => {
    if ((marker.current && !far) || centreLat === undefined || centreLng === undefined) return;
    map.current?.setView([centreLat, centreLng], MAP_DEFAULT.zoom, { animate: false });
  }, [centreLat, centreLng, far]);
  return (
    <div className="space-y-2">
      <div ref={el} role="group" aria-label={t.mapLabel} aria-describedby="pin-map-help" className="pin-map isolate h-72 w-full rounded-lg border border-sand" />
      <p id="pin-map-help" className="text-xs text-muted">{t.mapHelp}</p>
      <button type="button" onClick={() => map.current && report(map.current.getCenter())} className={btn}>
        {pin ? t.mapMove : t.mapPlace}
      </button>
    </div>
  );
}
