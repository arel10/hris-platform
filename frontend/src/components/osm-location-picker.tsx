"use client";

import { useEffect, useRef, useState } from "react";
import type * as LeafletNS from "leaflet";
import { IconMapPin, IconSearch } from "@/components/icons";

interface OsmLocationPickerProps {
  latitude: string;
  longitude: string;
  radiusMeters: number;
  onChange: (coords: { latitude: string; longitude: string; address?: string }) => void;
}

interface NominatimItem {
  place_id: number;
  display_name: string;
  lat: string;
  lon: string;
}

// Default fallback: Monas, Jakarta Pusat
const DEFAULT_LAT = -6.175392;
const DEFAULT_LNG = 106.827153;

function parseCoord(value: string, min: number, max: number): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const num = Number(trimmed);
  if (!Number.isFinite(num) || num < min || num > max) return null;
  return num;
}

export function OsmLocationPicker({
  latitude,
  longitude,
  radiusMeters,
  onChange,
}: OsmLocationPickerProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<LeafletNS.Map | null>(null);
  const markerRef = useRef<LeafletNS.Marker | null>(null);
  const circleRef = useRef<LeafletNS.Circle | null>(null);
  const leafletRef = useRef<typeof LeafletNS | null>(null);
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  const [query, setQuery] = useState("");
  const [searching, setSearching] = useState(false);
  const [results, setResults] = useState<NominatimItem[]>([]);
  const [searchError, setSearchError] = useState<string | null>(null);
  const [locating, setLocating] = useState(false);

  const parsedLat = parseCoord(latitude, -90, 90);
  const parsedLng = parseCoord(longitude, -180, 180);
  const hasPin = parsedLat !== null && parsedLng !== null;

  // Initialize Leaflet map client-side only
  useEffect(() => {
    let cancelled = false;
    let resizeTimer: number | undefined;

    async function init() {
      if (!containerRef.current || mapRef.current) return;
      const L = await import("leaflet");
      await import("leaflet/dist/leaflet.css");
      if (cancelled || !containerRef.current) return;

      leafletRef.current = L;
      const initLat = parseCoord(latitude, -90, 90) ?? DEFAULT_LAT;
      const initLng = parseCoord(longitude, -180, 180) ?? DEFAULT_LNG;

      const map = L.map(containerRef.current, {
        center: [initLat, initLng],
        zoom: parseCoord(latitude, -90, 90) !== null ? 16 : 12,
        zoomControl: true,
        scrollWheelZoom: true,
      });

      L.tileLayer("https://{s}.basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}{r}.png", {
        subdomains: "abcd",
        maxZoom: 20,
        attribution:
          '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noreferrer">OpenStreetMap</a> &copy; <a href="https://carto.com/attributions" target="_blank" rel="noreferrer">CARTO</a>',
      }).addTo(map);

      map.on("click", (e: LeafletNS.LeafletMouseEvent) => {
        const latStr = e.latlng.lat.toFixed(6);
        const lngStr = e.latlng.lng.toFixed(6);
        onChangeRef.current({ latitude: latStr, longitude: lngStr });
      });

      mapRef.current = map;

      // Ensure tiles render cleanly inside portal modals after mount animation
      resizeTimer = window.setTimeout(() => {
        map.invalidateSize();
      }, 180);
    }

    void init();

    return () => {
      cancelled = true;
      if (resizeTimer) window.clearTimeout(resizeTimer);
      if (mapRef.current) {
        mapRef.current.remove();
        mapRef.current = null;
        markerRef.current = null;
        circleRef.current = null;
      }
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Sync marker + geofence circle whenever lat/lng/radius changes
  useEffect(() => {
    const map = mapRef.current;
    const L = leafletRef.current;
    if (!map || !L) return;

    if (parsedLat === null || parsedLng === null) {
      if (markerRef.current) {
        markerRef.current.remove();
        markerRef.current = null;
      }
      if (circleRef.current) {
        circleRef.current.remove();
        circleRef.current = null;
      }
      return;
    }

    const latLng: [number, number] = [parsedLat, parsedLng];
    const safeRadius = Number.isFinite(radiusMeters) && radiusMeters > 0 ? radiusMeters : 100;

    if (!markerRef.current) {
      const icon = L.divIcon({
        className: "ranah-osm-pin",
        html: `<div style="width:28px;height:28px;border-radius:9999px;background:#18181B;border:3px solid #FFFFFF;box-shadow:0 4px 12px rgba(24,24,27,0.35);display:grid;place-items:center;"><div style="width:9px;height:9px;border-radius:9999px;background:#10B981;"></div></div>`,
        iconSize: [28, 28],
        iconAnchor: [14, 14],
      });
      const marker = L.marker(latLng, { icon, draggable: true }).addTo(map);
      marker.on("dragend", () => {
        const pos = marker.getLatLng();
        onChangeRef.current({
          latitude: pos.lat.toFixed(6),
          longitude: pos.lng.toFixed(6),
        });
      });
      markerRef.current = marker;
    } else {
      markerRef.current.setLatLng(latLng);
    }

    if (!circleRef.current) {
      circleRef.current = L.circle(latLng, {
        radius: safeRadius,
        color: "#059669",
        weight: 2,
        fillColor: "#10B981",
        fillOpacity: 0.16,
      }).addTo(map);
    } else {
      circleRef.current.setLatLng(latLng);
      circleRef.current.setRadius(safeRadius);
    }

    const currentCenter = map.getCenter();
    const dist = map.distance(currentCenter, latLng);
    if (dist > 80) {
      map.setView(latLng, Math.max(map.getZoom(), 16), { animate: true });
    }
  }, [parsedLat, parsedLng, radiusMeters]);

  async function searchAddress() {
    const q = query.trim();
    if (!q) return;
    setSearching(true);
    setSearchError(null);
    setResults([]);
    try {
      const url = `https://nominatim.openstreetmap.org/search?format=json&limit=5&countrycodes=id&q=${encodeURIComponent(q)}`;
      const res = await fetch(url, {
        headers: { Accept: "application/json" },
      });
      if (!res.ok) throw new Error("Gagal mencari alamat di OpenStreetMap.");
      const data = (await res.json()) as NominatimItem[];
      if (data.length === 0) {
        setSearchError("Lokasi tidak ditemukan. Coba kata kunci yang lebih umum atau klik langsung di peta.");
      } else {
        setResults(data);
      }
    } catch {
      setSearchError("Tidak dapat terhubung ke layanan pencarian OpenStreetMap.");
    } finally {
      setSearching(false);
    }
  }

  function pickSuggestion(item: NominatimItem) {
    const lat = Number(item.lat);
    const lon = Number(item.lon);
    if (Number.isFinite(lat) && Number.isFinite(lon)) {
      onChange({
        latitude: lat.toFixed(6),
        longitude: lon.toFixed(6),
        address: item.display_name,
      });
      if (mapRef.current) {
        mapRef.current.setView([lat, lon], 17, { animate: true });
      }
    }
    setResults([]);
    setQuery(item.display_name);
  }

  function useCurrentLocation() {
    if (!navigator.geolocation) {
      setSearchError("Browser ini tidak mendukung deteksi lokasi otomatis.");
      return;
    }
    setLocating(true);
    setSearchError(null);
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        const lat = pos.coords.latitude;
        const lng = pos.coords.longitude;
        onChange({
          latitude: lat.toFixed(6),
          longitude: lng.toFixed(6),
        });
        if (mapRef.current) {
          mapRef.current.setView([lat, lng], 17, { animate: true });
        }
        setLocating(false);
      },
      () => {
        setSearchError("Izin lokasi ditolak atau perangkat tidak dapat membaca GPS.");
        setLocating(false);
      },
      { enableHighAccuracy: true, timeout: 8000 }
    );
  }

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <label className="text-[12.5px] font-medium text-ink">
          Peta Lokasi Kantor (OpenStreetMap)
        </label>
        <button
          type="button"
          onClick={useCurrentLocation}
          disabled={locating}
          className="inline-flex items-center gap-1.5 rounded-lg border border-line bg-surface px-2.5 py-1 text-[11.5px] font-medium text-ink transition hover:border-line-strong hover:bg-canvas disabled:opacity-50"
        >
          <IconMapPin size={13} className="text-accent" />
          <span>{locating ? "Mendeteksi..." : "Gunakan lokasi saya"}</span>
        </button>
      </div>

      {/* Search bar Nominatim */}
      <div className="relative">
        <div className="flex gap-2">
          <div className="relative flex-1">
            <IconSearch
              size={14}
              className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint"
            />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void searchAddress();
                }
              }}
              placeholder="Cari gedung, jalan, atau kota (mis. Sudirman Jakarta)..."
              className="w-full rounded-xl border border-line bg-surface py-2 pl-9 pr-3 text-[13px] text-ink placeholder:text-faint transition focus:border-ink focus:outline-none focus:ring-2 focus:ring-ink/10"
            />
          </div>
          <button
            type="button"
            onClick={() => void searchAddress()}
            disabled={searching || !query.trim()}
            className="shrink-0 rounded-xl border border-line bg-surface px-3.5 py-2 text-[12.5px] font-medium text-ink transition hover:bg-canvas disabled:opacity-50"
          >
            {searching ? "Mencari..." : "Cari"}
          </button>
        </div>

        {results.length > 0 && (
          <ul className="absolute left-0 right-0 top-[calc(100%+6px)] z-[1000] max-h-48 overflow-y-auto rounded-xl border border-line bg-surface py-1 shadow-lg">
            {results.map((item) => (
              <li key={item.place_id}>
                <button
                  type="button"
                  onClick={() => pickSuggestion(item)}
                  className="flex w-full items-start gap-2 px-3 py-2 text-left text-[12.5px] text-ink transition hover:bg-canvas"
                >
                  <IconMapPin size={14} className="mt-0.5 shrink-0 text-accent" />
                  <span className="line-clamp-2 leading-snug">{item.display_name}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      {searchError && (
        <p className="text-[12px] text-amber-700">{searchError}</p>
      )}

      {/* Interactive Leaflet Map */}
      <div className="relative overflow-hidden rounded-xl border border-line bg-canvas">
        <div ref={containerRef} className="h-[260px] w-full z-0" />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px] text-muted">
        <span>
          Klik di peta atau geser pin untuk menentukan titik kantor. Lingkaran hijau menunjukkan radius geofence ({Number.isFinite(radiusMeters) && radiusMeters > 0 ? radiusMeters : 100} m).
        </span>
        {hasPin && (
          <span className="font-mono text-ink">
            {parsedLat.toFixed(6)}, {parsedLng.toFixed(6)}
          </span>
        )}
      </div>
    </div>
  );
}
