"use client";

import { useEffect, useRef, useState } from "react";
import type * as LeafletNS from "leaflet";
import { IconMapPin, IconSearch, IconX } from "@/components/icons";

interface OsmLocationPickerProps {
  latitude: string;
  longitude: string;
  radiusMeters: number;
  mapHeightClass?: string;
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

type MapLayerMode = "street" | "satellite";

const TILE_LAYERS: Record<MapLayerMode, { url: string; attribution: string; maxZoom: number }> = {
  street: {
    url: "https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/{z}/{y}/{x}",
    attribution: "Tiles &copy; Esri &mdash; Esri, TomTom, GIS User Community",
    maxZoom: 19,
  },
  satellite: {
    url: "https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}",
    attribution: "Tiles &copy; Esri &mdash; Source: Esri, Maxar, Earthstar Geographics",
    maxZoom: 19,
  },
};

function parseCoord(value: string, min: number, max: number): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const num = Number(trimmed);
  if (!Number.isFinite(num) || num < min || num > max) return null;
  return num;
}

function isNominatimItem(v: unknown): v is NominatimItem {
  if (!v || typeof v !== "object") return false;
  const o = v as Record<string, unknown>;
  return (
    typeof o.place_id === "number" &&
    typeof o.display_name === "string" &&
    typeof o.lat === "string" &&
    typeof o.lon === "string"
  );
}

export function OsmLocationPicker({
  latitude,
  longitude,
  radiusMeters,
  mapHeightClass = "h-[260px]",
  onChange,
}: OsmLocationPickerProps) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const searchBoxRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<LeafletNS.Map | null>(null);
  const tileLayerRef = useRef<LeafletNS.TileLayer | null>(null);
  const markerRef = useRef<LeafletNS.Marker | null>(null);
  const circleRef = useRef<LeafletNS.Circle | null>(null);
  const leafletRef = useRef<typeof LeafletNS | null>(null);
  const searchAbortRef = useRef<AbortController | null>(null);
  const mountedRef = useRef(true);
  const onChangeRef = useRef(onChange);

  useEffect(() => {
    onChangeRef.current = onChange;
  }, [onChange]);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      searchAbortRef.current?.abort();
    };
  }, []);

  const [mapReady, setMapReady] = useState(false);
  const [layerMode, setLayerMode] = useState<MapLayerMode>("street");
  const [query, setQuery] = useState("");
  const [searching, setSearching] = useState(false);
  const [results, setResults] = useState<NominatimItem[]>([]);
  const [searchError, setSearchError] = useState<string | null>(null);
  const [locating, setLocating] = useState(false);

  const parsedLat = parseCoord(latitude, -90, 90);
  const parsedLng = parseCoord(longitude, -180, 180);
  const hasPin = parsedLat !== null && parsedLng !== null;

  // Tutup dropdown hasil pencarian saat klik di luar atau menekan Escape.
  useEffect(() => {
    if (results.length === 0) return;
    const onPointerDown = (e: MouseEvent) => {
      if (searchBoxRef.current && !searchBoxRef.current.contains(e.target as Node)) {
        setResults([]);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setResults([]);
    };
    document.addEventListener("mousedown", onPointerDown);
    window.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [results.length]);

  // Inisialisasi peta Leaflet di sisi klien.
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

      map.on("click", (e: LeafletNS.LeafletMouseEvent) => {
        const latStr = e.latlng.lat.toFixed(6);
        const lngStr = e.latlng.lng.toFixed(6);
        onChangeRef.current({ latitude: latStr, longitude: lngStr });
      });

      mapRef.current = map;
      setMapReady(true);

      // Pastikan tile ter-render sempurna setelah animasi modal selesai.
      resizeTimer = window.setTimeout(() => {
        map.invalidateSize();
      }, 180);
    }

    void init();

    return () => {
      cancelled = true;
      setMapReady(false);
      if (resizeTimer) window.clearTimeout(resizeTimer);
      if (mapRef.current) {
        mapRef.current.remove();
        mapRef.current = null;
        tileLayerRef.current = null;
        markerRef.current = null;
        circleRef.current = null;
      }
    };
  }, []);

  // Ganti tile layer (Jalan / Satelit) tanpa mereset pin atau posisi peta.
  useEffect(() => {
    const map = mapRef.current;
    const L = leafletRef.current;
    if (!mapReady || !map || !L) return;
    if (tileLayerRef.current) {
      tileLayerRef.current.remove();
    }
    const cfg = TILE_LAYERS[layerMode];
    tileLayerRef.current = L.tileLayer(cfg.url, {
      maxZoom: cfg.maxZoom,
      attribution: cfg.attribution,
    }).addTo(map);
  }, [mapReady, layerMode]);

  // Sinkronkan pin & lingkaran geofence saat peta siap atau koordinat/radius berubah.
  useEffect(() => {
    const map = mapRef.current;
    const L = leafletRef.current;
    if (!mapReady || !map || !L) return;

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
  }, [mapReady, parsedLat, parsedLng, radiusMeters]);

  async function searchAddress() {
    const q = query.trim();
    if (!q) return;
    searchAbortRef.current?.abort();
    const ac = new AbortController();
    searchAbortRef.current = ac;

    setSearching(true);
    setSearchError(null);
    setResults([]);
    try {
      const url = `https://nominatim.openstreetmap.org/search?format=json&limit=5&countrycodes=id&q=${encodeURIComponent(q)}`;
      const res = await fetch(url, {
        headers: { Accept: "application/json" },
        signal: ac.signal,
      });
      if (!res.ok) throw new Error("Gagal mencari alamat di OpenStreetMap.");
      const raw: unknown = await res.json();
      const data = Array.isArray(raw) ? raw.filter(isNominatimItem) : [];
      if (!mountedRef.current) return;
      if (data.length === 0) {
        setSearchError("Lokasi tidak ditemukan. Coba kata kunci yang lebih umum atau klik langsung di peta.");
      } else {
        setResults(data);
      }
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      if (mountedRef.current) {
        setSearchError("Tidak dapat terhubung ke layanan pencarian OpenStreetMap.");
      }
    } finally {
      if (mountedRef.current && !ac.signal.aborted) {
        setSearching(false);
      }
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
        if (!mountedRef.current) return;
        const lat = pos.coords.latitude;
        const lng = pos.coords.longitude;
        onChangeRef.current({
          latitude: lat.toFixed(6),
          longitude: lng.toFixed(6),
        });
        if (mapRef.current) {
          mapRef.current.setView([lat, lng], 17, { animate: true });
        }
        setLocating(false);
      },
      () => {
        if (!mountedRef.current) return;
        setSearchError("Izin lokasi ditolak atau perangkat tidak dapat membaca GPS.");
        setLocating(false);
      },
      { enableHighAccuracy: true, timeout: 8000 }
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="inline-flex h-6 w-6 items-center justify-center rounded-lg bg-emerald-50 text-accent">
            <IconMapPin size={14} />
          </span>
          <label className="text-[13px] font-semibold text-ink">
            Titik Peta &amp; Area Geofence
          </label>
        </div>
        <div className="flex items-center gap-1.5">
          <div
            role="group"
            aria-label="Mode tampilan peta"
            className="inline-flex rounded-lg border border-line bg-surface p-0.5 text-[11px]"
          >
            <button
              type="button"
              onClick={() => setLayerMode("street")}
              className={`rounded-md px-2.5 py-1 font-medium transition ${
                layerMode === "street" ? "bg-ink text-white shadow-xs" : "text-muted hover:text-ink"
              }`}
            >
              Peta
            </button>
            <button
              type="button"
              onClick={() => setLayerMode("satellite")}
              className={`rounded-md px-2.5 py-1 font-medium transition ${
                layerMode === "satellite" ? "bg-ink text-white shadow-xs" : "text-muted hover:text-ink"
              }`}
            >
              Satelit
            </button>
          </div>
          <button
            type="button"
            onClick={useCurrentLocation}
            disabled={locating}
            className="inline-flex items-center gap-1.5 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-[11.5px] font-medium text-ink transition hover:border-line-strong hover:bg-canvas disabled:opacity-50"
          >
            <IconMapPin size={13} className="text-accent" />
            <span>{locating ? "Mendeteksi..." : "Lokasi saya"}</span>
          </button>
        </div>
      </div>

      {/* Search bar Nominatim */}
      <div ref={searchBoxRef} className="relative">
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
              placeholder="Cari nama gedung, jalan, atau area kantor…"
              className="w-full rounded-xl border border-line bg-surface py-2 pl-9 pr-8 text-[13px] text-ink placeholder:text-faint transition focus:border-ink focus:outline-none focus:ring-2 focus:ring-ink/10"
            />
            {query && (
              <button
                type="button"
                aria-label="Hapus kata kunci"
                onClick={() => {
                  setQuery("");
                  setResults([]);
                  setSearchError(null);
                }}
                className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-0.5 text-faint hover:text-ink"
              >
                <IconX size={13} />
              </button>
            )}
          </div>
          <button
            type="button"
            onClick={() => void searchAddress()}
            disabled={searching || !query.trim()}
            className="shrink-0 rounded-xl bg-ink px-3.5 py-2 text-[12.5px] font-medium text-white transition hover:bg-zinc-800 disabled:opacity-45"
          >
            {searching ? "Mencari…" : "Cari"}
          </button>
        </div>

        {results.length > 0 && (
          <ul className="absolute left-0 right-0 top-[calc(100%+6px)] z-[1000] max-h-52 overflow-y-auto rounded-xl border border-line bg-surface py-1 shadow-pop">
            {results.map((item) => (
              <li key={item.place_id}>
                <button
                  type="button"
                  onClick={() => pickSuggestion(item)}
                  className="flex w-full items-start gap-2.5 px-3 py-2 text-left text-[12.5px] text-ink transition hover:bg-subtle"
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
        <p className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-1.5 text-[12px] text-amber-800">
          {searchError}
        </p>
      )}

      {/* Interactive Leaflet Map */}
      <div className="relative overflow-hidden rounded-xl border border-line bg-canvas shadow-xs">
        <div ref={containerRef} className={`${mapHeightClass} w-full z-0`} />
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px] text-muted">
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2 w-2 rounded-full bg-accent" aria-hidden="true" />
          Klik di peta atau geser pin untuk memindahkan titik kantor.
        </span>
        {hasPin && (
          <span className="rounded-md border border-line bg-surface px-2 py-0.5 font-mono text-[11px] font-medium text-ink tabular-nums">
            {parsedLat.toFixed(6)}, {parsedLng.toFixed(6)}
          </span>
        )}
      </div>
    </div>
  );
}
