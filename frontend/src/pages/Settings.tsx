import { FolderOpen, FolderPlus, Info, RefreshCw, Save, Server, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { usePlatform } from '../hooks/usePlatform';
import { api } from '../services/api';
import type { HealthInfo, Library } from '../types/media';

export function Settings() {
  const { hasNativeFolderPicker, isDesktop, isMobile, selectMediaFolder } = usePlatform();
  const appVersion = typeof __APP_VERSION__ !== 'undefined' ? __APP_VERSION__ : '0.0.0';
  const platformLabel = isMobile ? 'Android APK' : isDesktop ? 'Windows Desktop' : 'Web Browser';
  const [libraries, setLibraries] = useState<Library[]>([]);
  const [health, setHealth] = useState<HealthInfo | null>(null);
  const [tmdbKey, setTmdbKey] = useState('');
  const [folderPath, setFolderPath] = useState('');
  const [folderName, setFolderName] = useState('');
  const [mediaType, setMediaType] = useState<'mixed' | 'movies' | 'series'>('mixed');
  const [statusMsg, setStatusMsg] = useState('');
  const [scanningId, setScanningId] = useState<number | null>(null);

  const loadAll = useCallback(async () => {
    try {
      const [libs, h, settings] = await Promise.all([
        api.listLibraries(),
        api.getHealth(),
        api.getSettings(),
      ]);
      setLibraries(libs);
      setHealth(h);
      setTmdbKey(settings.tmdb_api_key || '');
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : 'Failed to load settings');
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleBrowseFolder = async () => {
    const picked = await selectMediaFolder();
    if (picked) {
      setFolderPath(picked);
      if (!folderName.trim()) {
        const parts = picked.split(/[\\/]/).filter(Boolean);
        setFolderName(parts[parts.length - 1] || 'Media');
      }
    }
  };

  const handleAddLibrary = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!folderPath.trim()) return;
    setStatusMsg('');
    try {
      const lib = await api.createLibrary({
        name: folderName.trim() || folderPath.trim(),
        folder_path: folderPath.trim(),
        media_type: mediaType,
      });
      setFolderPath('');
      setFolderName('');
      setStatusMsg(`Added "${lib.name}". Initial scan started...`);
      await loadAll();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : 'Failed to add folder');
    }
  };

  const handleScanLibrary = async (id: number) => {
    setScanningId(id);
    setStatusMsg('');
    try {
      const sum = await api.scanLibrary(id);
      setStatusMsg(
        sum.unavailable
          ? 'Drive disconnected: preserved watch history and marked items temporarily offline.'
          : `Scanned ${sum.scanned} videos and ${sum.subtitles} subtitle tracks.`,
      );
      await loadAll();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : 'Scan failed');
    } finally {
      setScanningId(null);
    }
  };

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await api.saveSettings({ tmdb_api_key: tmdbKey.trim() });
      setStatusMsg('Settings saved.');
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : 'Failed to save settings');
    }
  };

  return (
    <div className="mx-auto max-w-4xl space-y-8">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-[#F5F5F3]">Server & Library Settings</h1>
          <p className="text-xs text-[#9E9E98] mt-1">
            Configure local SSD folders, optional offline-first TMDB metadata caching, and LAN mobile access.
          </p>
        </div>
        <span className="inline-flex items-center gap-1.5 rounded border border-[#2A2A27] bg-[#1A1A18] px-2.5 py-1 text-xs font-mono text-[#C5A46D]">
          <span>v{appVersion}</span>
          <span className="text-[#9E9E98]">·</span>
          <span className="text-[#F5F5F3]">{platformLabel}</span>
        </span>
      </div>

      {statusMsg && (
        <div className="rounded border border-[#C5A46D] bg-[#1A1A18] px-4 py-2.5 text-xs text-[#F5F5F3]">
          {statusMsg}
        </div>
      )}

      {/* Server & LAN Pairing Info */}
      {health && (
        <section className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-5 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Server className="h-4 w-4 text-[#C5A46D]" />
              <h2 className="text-sm font-semibold text-[#F5F5F3]">LAN Server Status</h2>
            </div>
            <span
              className={`rounded border px-2 py-0.5 text-[11px] font-mono ${
                health.ffmpeg_available
                  ? 'border-[#C5A46D] text-[#C5A46D]'
                  : 'border-[#2A2A27] text-[#9E9E98]'
              }`}
            >
              {health.ffmpeg_available ? 'FFmpeg Ready (.mkv remux enabled)' : 'FFmpeg Not Found (Direct Play)'}
            </span>
          </div>
          <p className="text-xs text-[#9E9E98]">
            Enter one of these addresses in the CineVault Android app to stream from this PC over Wi-Fi or Tailscale:
          </p>
          <div className="flex flex-wrap gap-2">
            {health.urls.length > 0 ? (
              health.urls.map((url) => (
                <code
                  key={url}
                  className="rounded border border-[#2A2A27] bg-[#111110] px-3 py-1.5 text-xs font-mono text-[#C5A46D]"
                >
                  {url}
                </code>
              ))
            ) : (
              <code className="rounded border border-[#2A2A27] bg-[#111110] px-3 py-1.5 text-xs font-mono text-[#9E9E98]">
                http://127.0.0.1:{health.port}
              </code>
            )}
          </div>
        </section>
      )}

      {/* Add Library Folder */}
      <section className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-5 space-y-4">
        <h2 className="text-sm font-semibold text-[#F5F5F3]">Media Folders</h2>

        <form onSubmit={handleAddLibrary} className="grid grid-cols-1 sm:grid-cols-12 gap-3">
          <div className="sm:col-span-5 flex gap-2">
            <input
              type="text"
              value={folderPath}
              onChange={(e) => setFolderPath(e.target.value)}
              placeholder="D:\Movies"
              className="w-full rounded border border-[#2A2A27] bg-[#111110] px-3 py-2 text-xs text-[#F5F5F3] placeholder:text-[#9E9E98]"
            />
            {hasNativeFolderPicker && (
              <button
                type="button"
                onClick={() => void handleBrowseFolder()}
                title="Browse folder"
                className="shrink-0 rounded border border-[#2A2A27] bg-[#242421] px-3 py-2 text-xs text-[#F5F5F3] hover:border-[#C5A46D]"
              >
                <FolderOpen className="h-4 w-4 text-[#C5A46D]" />
              </button>
            )}
          </div>
          <input
            type="text"
            value={folderName}
            onChange={(e) => setFolderName(e.target.value)}
            placeholder="Display Name (e.g. Cinema)"
            className="sm:col-span-3 rounded border border-[#2A2A27] bg-[#111110] px-3 py-2 text-xs text-[#F5F5F3] placeholder:text-[#9E9E98]"
          />
          <select
            value={mediaType}
            onChange={(e) => setMediaType(e.target.value as 'mixed' | 'movies' | 'series')}
            className="sm:col-span-2 rounded border border-[#2A2A27] bg-[#111110] px-2.5 py-2 text-xs text-[#F5F5F3]"
          >
            <option value="mixed">Mixed</option>
            <option value="movies">Movies</option>
            <option value="series">Series</option>
          </select>
          <button
            type="submit"
            data-nav-item="true"
            className="sm:col-span-2 inline-flex items-center justify-center gap-1.5 rounded bg-[#C5A46D] px-3 py-2 text-xs font-semibold text-[#111110]"
          >
            <FolderPlus className="h-3.5 w-3.5" />
            Add
          </button>
        </form>

        <div className="divide-y divide-[#2A2A27] border-t border-[#2A2A27]">
          {libraries.length === 0 ? (
            <p className="py-4 text-xs text-[#9E9E98]">No library folders added yet.</p>
          ) : (
            libraries.map((lib) => (
              <div key={lib.id} className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 py-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-sm font-medium text-[#F5F5F3]">{lib.name}</span>
                    <span className="rounded border border-[#2A2A27] bg-[#111110] px-1.5 py-0.5 text-[10px] font-mono uppercase text-[#9E9E98]">
                      {lib.media_type} · {lib.item_count} items
                    </span>
                  </div>
                  <p className="text-xs font-mono text-[#9E9E98] truncate mt-0.5">{lib.folder_path}</p>
                </div>

                <div className="flex items-center gap-2 shrink-0">
                  <button
                    type="button"
                    disabled={scanningId === lib.id}
                    onClick={() => void handleScanLibrary(lib.id)}
                    className="inline-flex items-center gap-1.5 rounded border border-[#2A2A27] bg-[#111110] px-3 py-1.5 text-xs text-[#F5F5F3] hover:bg-[#242421]"
                  >
                    <RefreshCw className={`h-3.5 w-3.5 text-[#C5A46D] ${scanningId === lib.id ? 'animate-spin' : ''}`} />
                    Scan
                  </button>
                  <button
                    type="button"
                    onClick={async () => {
                      await api.deleteLibrary(lib.id);
                      await loadAll();
                    }}
                    aria-label={`Remove ${lib.name}`}
                    className="rounded border border-[#2A2A27] bg-[#111110] p-1.5 text-[#9E9E98] hover:text-[#F5F5F3]"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
      </section>

      {/* Optional TMDB Enrichment */}
      <section className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-5 space-y-3">
        <h2 className="text-sm font-semibold text-[#F5F5F3]">Posters & Metadata (Offline-First)</h2>
        <p className="text-xs text-[#9E9E98]">
          During scan, CineVault automatically searches the internet for movie &amp; series posters (no API key required) and caches them locally for offline playback, falling back to FFmpeg video frame thumbnails if offline. Optionally add a TMDB key below for higher-resolution TMDB backdrops &amp; collections.
        </p>
        <form onSubmit={handleSaveSettings} className="flex flex-col sm:flex-row gap-3">
          <input
            type="password"
            value={tmdbKey}
            onChange={(e) => setTmdbKey(e.target.value)}
            placeholder="TMDB API Key (v3) or Bearer Token (v4)"
            className="w-full rounded border border-[#2A2A27] bg-[#111110] px-3 py-2 text-xs font-mono text-[#F5F5F3] placeholder:text-[#9E9E98]"
          />
          <button
            type="submit"
            className="inline-flex items-center justify-center gap-1.5 rounded border border-[#2A2A27] bg-[#242421] px-4 py-2 text-xs font-medium text-[#F5F5F3] hover:border-[#C5A46D] shrink-0"
          >
            <Save className="h-3.5 w-3.5 text-[#C5A46D]" />
            Save Key
          </button>
        </form>
      </section>

      {/* Application Version Info */}
      <section className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <Info className="h-4 w-4 text-[#C5A46D]" />
            <div>
              <h2 className="text-sm font-semibold text-[#F5F5F3]">Application Info</h2>
              <p className="text-xs text-[#9E9E98]">Installed client build version and runtime platform.</p>
            </div>
          </div>
          <div className="flex items-center gap-2 font-mono text-xs">
            <span className="rounded border border-[#2A2A27] bg-[#111110] px-2.5 py-1 text-[#9E9E98]">
              {platformLabel}
            </span>
            <span className="rounded border border-[#C5A46D] bg-[#111110] px-2.5 py-1 font-semibold text-[#C5A46D]">
              v{appVersion}
            </span>
          </div>
        </div>
      </section>
    </div>
  );
}
