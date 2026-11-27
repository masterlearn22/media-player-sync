import { Capacitor } from '@capacitor/core';
import type {
  Collection,
  CollectionDetail,
  HealthInfo,
  HomePayload,
  Library,
  MediaDetail,
  MediaItem,
  RoomSummary,
  ScanSummary,
  SearchResult,
  WatchProgress,
} from '../types/media';

const SERVER_URL_KEY = 'cinevault_server_url';
const SAVED_SERVERS_KEY = 'cinevault_saved_servers';
const DEFAULT_DESKTOP_URL = 'http://127.0.0.1:8096';

export function isWailsRuntime(): boolean {
  return typeof window !== 'undefined' && Boolean((window as unknown as { go?: unknown }).go);
}

export function isCapacitorRuntime(): boolean {
  try {
    return Capacitor.isNativePlatform();
  } catch {
    return false;
  }
}

export function normalizeServerUrl(input: string): string {
  const trimmed = input.trim().replace(/\/+$/, '');
  if (!trimmed) return '';
  if (/^https?:\/\//i.test(trimmed)) {
    return trimmed;
  }
  if (/:\d+$/.test(trimmed)) {
    return `http://${trimmed}`;
  }
  return `http://${trimmed}:8096`;
}

export function getStoredServerUrl(): string {
  if (isWailsRuntime()) {
    return DEFAULT_DESKTOP_URL;
  }
  const saved = localStorage.getItem(SERVER_URL_KEY);
  if (saved) return saved;
  if (isCapacitorRuntime()) {
    return '';
  }
  return DEFAULT_DESKTOP_URL;
}

export function setStoredServerUrl(rawUrl: string): string {
  const normalized = normalizeServerUrl(rawUrl);
  if (!normalized) {
    localStorage.removeItem(SERVER_URL_KEY);
    return '';
  }
  localStorage.setItem(SERVER_URL_KEY, normalized);

  const list = getSavedServers();
  const next = [normalized, ...list.filter((u) => u !== normalized)].slice(0, 6);
  localStorage.setItem(SAVED_SERVERS_KEY, JSON.stringify(next));
  return normalized;
}

export function getSavedServers(): string[] {
  try {
    const raw = localStorage.getItem(SAVED_SERVERS_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((x) => typeof x === 'string') : [];
  } catch {
    return [];
  }
}

export function resolveAssetUrl(pathOrUrl?: string): string {
  if (!pathOrUrl) return '';
  if (/^(https?:|blob:|data:)/i.test(pathOrUrl)) {
    return pathOrUrl;
  }
  const base = getStoredServerUrl();
  if (!base) return pathOrUrl;
  return `${base}${pathOrUrl.startsWith('/') ? '' : '/'}${pathOrUrl}`;
}

export function buildStreamUrl(mediaId: number, opts?: { startSec?: number; remux?: boolean }): string {
  const base = getStoredServerUrl();
  const params = new URLSearchParams();
  if (opts?.remux) params.set('remux', '1');
  if (opts?.startSec && opts.startSec > 0) params.set('start', opts.startSec.toFixed(2));
  const qs = params.toString();
  return `${base}/api/stream/${mediaId}${qs ? `?${qs}` : ''}`;
}

export function buildWebSocketUrl(room: string, device: string, clientId: string): string {
  const base = getStoredServerUrl();
  const wsBase = base.replace(/^http:/i, 'ws:').replace(/^https:/i, 'wss:');
  const params = new URLSearchParams({
    room: room.toUpperCase() || 'ROOM-101',
    device,
    client_id: clientId,
  });
  return `${wsBase}/ws/sync?${params.toString()}`;
}

async function request<T>(path: string, init?: RequestInit, overrideBase?: string): Promise<T> {
  const base = overrideBase ?? getStoredServerUrl();
  if (!base) {
    throw new Error('No CineVault server URL configured');
  }

  const res = await fetch(`${base}${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  });

  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const data = await res.json();
      if (data?.error) msg = data.error;
    } catch {
      // ignore non-json error body
    }
    throw new Error(msg);
  }

  return res.json() as Promise<T>;
}

export const api = {
  testConnection: (rawUrl: string) => request<HealthInfo>('/api/health', undefined, normalizeServerUrl(rawUrl)),
  getHealth: () => request<HealthInfo>('/api/health'),

  listLibraries: () => request<Library[]>('/api/libraries'),
  createLibrary: (payload: { name: string; folder_path: string; media_type: 'movies' | 'series' | 'mixed' }) =>
    request<Library>('/api/libraries', { method: 'POST', body: JSON.stringify(payload) }),
  deleteLibrary: (id: number) => request<{ deleted: boolean }>(`/api/libraries/${id}`, { method: 'DELETE' }),
  scanLibrary: (id: number) => request<ScanSummary>(`/api/libraries/${id}/scan`, { method: 'POST' }),
  scanAll: () => request<ScanSummary[]>('/api/scan', { method: 'POST' }),

  getHome: () => request<HomePayload>('/api/home'),
  listMedia: (params?: { libraryId?: number; type?: string; q?: string }) => {
    const qs = new URLSearchParams();
    if (params?.libraryId) qs.set('library_id', String(params.libraryId));
    if (params?.type) qs.set('type', params.type);
    if (params?.q) qs.set('q', params.q);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return request<MediaItem[]>(`/api/media${suffix}`);
  },
  getMediaDetail: (id: number) => request<MediaDetail>(`/api/media/${id}`),
  enrichMedia: (id: number) => request<MediaItem>(`/api/media/${id}/enrich`, { method: 'POST' }),

  listCollections: () => request<Collection[]>('/api/collections'),
  getCollectionDetail: (id: number, sort?: string) =>
    request<CollectionDetail>(`/api/collections/${id}${sort ? `?sort=${encodeURIComponent(sort)}` : ''}`),
  updateCollectionOrder: (
    id: number,
    sortMode: 'chronological' | 'release' | 'alphabetical',
    order: Array<{ media_id: number; chronological_order: number }>,
  ) =>
    request<CollectionDetail>(`/api/collections/${id}/order`, {
      method: 'PATCH',
      body: JSON.stringify({ sort_mode: sortMode, order }),
    }),
  autoOrderCollection: (id: number) =>
    request<CollectionDetail>(`/api/collections/${id}/auto-order`, { method: 'POST' }),

  saveProgress: (mediaId: number, positionSec: number, durationSec: number) =>
    request<WatchProgress>('/api/progress', {
      method: 'POST',
      body: JSON.stringify({
        media_id: mediaId,
        position_sec: positionSec,
        duration_sec: durationSec,
      }),
    }),
  deleteProgress: (mediaId: number) =>
    request<{ deleted: boolean }>(`/api/progress/${mediaId}`, { method: 'DELETE' }),

  openFile: (path: string) =>
    request<{ media_id: number; file_path: string }>('/api/open-file', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path }),
    }),

  search: (q: string) => request<SearchResult>(`/api/search?q=${encodeURIComponent(q)}`),

  getSettings: () => request<Record<string, string>>('/api/settings'),
  saveSettings: (settings: Record<string, string>) =>
    request<Record<string, string>>('/api/settings', {
      method: 'PUT',
      body: JSON.stringify(settings),
    }),

  listSyncRooms: () => request<RoomSummary[]>('/api/sync/rooms'),
};
