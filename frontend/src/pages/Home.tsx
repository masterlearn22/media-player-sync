import { FolderKanban, FolderPlus, Radio, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { CollectionRow } from '../components/CollectionRow';
import { MediaCard } from '../components/MediaCard';
import { SeriesDetailModal } from '../components/SeriesDetailModal';
import { api, resolveAssetUrl } from '../services/api';
import type { AppRoute, HomePayload, MediaItem } from '../types/media';
import { groupMediaItems, type SeriesGroup } from '../utils/groupMedia';

interface HomeProps {
  onNavigate: (route: AppRoute) => void;
}

export function Home({ onNavigate }: HomeProps) {
  const [data, setData] = useState<HomePayload | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [scanning, setScanning] = useState(false);
  const [activeSeries, setActiveSeries] = useState<SeriesGroup | null>(null);

  const loadHome = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await api.getHome();
      setData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to load CineVault server');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadHome();
  }, [loadHome]);

  const handlePlay = (item: MediaItem) => {
    onNavigate({
      page: 'player',
      mediaId: item.id,
      startAt: item.progress && !item.progress.is_completed ? item.progress.position_sec : 0,
    });
  };

  const handleRemoveHistory = async (item: MediaItem) => {
    setData((prev) =>
      prev
        ? {
            ...prev,
            continue_watching: prev.continue_watching.filter((cwItem) => cwItem.id !== item.id),
            recently_added: prev.recently_added.map((rec) =>
              rec.id === item.id ? { ...rec, progress: undefined } : rec,
            ),
          }
        : prev,
    );
    try {
      await api.deleteProgress(item.id);
    } catch {
      await loadHome();
    }
  };

  const handleRescan = async () => {
    setScanning(true);
    try {
      await api.scanAll();
      await loadHome();
    } catch {
      // ignore
    } finally {
      setScanning(false);
    }
  };

  const cw = data?.continue_watching ?? [];
  const cols = data?.collections ?? [];
  const recent = data?.recently_added ?? [];
  const groupedRecent = useMemo(() => groupMediaItems(recent), [recent]);

  if (loading) {
    return (
      <div className="space-y-8 py-4">
        <div className="h-6 w-44 rounded bg-[#1A1A18]" />
        <div className="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-6 gap-4">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="aspect-[2/3] rounded-md border border-[#2A2A27] bg-[#1A1A18]" />
          ))}
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="mx-auto max-w-lg rounded-md border border-[#2A2A27] bg-[#1A1A18] p-6 text-center space-y-4">
        <h2 className="text-lg font-semibold text-[#F5F5F3]">Server Connection Unavailable</h2>
        <p className="text-sm text-[#9E9E98]">{error}</p>
        <div className="flex flex-wrap justify-center gap-3">
          <button
            type="button"
            data-nav-item="true"
            onClick={() => void loadHome()}
            className="rounded border border-[#2A2A27] bg-[#242421] px-4 py-2 text-xs font-medium text-[#F5F5F3] hover:border-[#C5A46D]"
          >
            Retry
          </button>
          <button
            type="button"
            data-nav-item="true"
            onClick={() => onNavigate({ page: 'connect' })}
            className="rounded bg-[#C5A46D] px-4 py-2 text-xs font-semibold text-[#111110]"
          >
            Connect / Offline Mode
          </button>
        </div>
      </div>
    );
  }

  const isEmpty = cw.length === 0 && cols.length === 0 && recent.length === 0;

  if (isEmpty) {
    return (
      <div className="mx-auto max-w-xl rounded-md border border-[#2A2A27] bg-[#1A1A18] p-8 text-center space-y-5 shadow-card">
        <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-md border border-[#2A2A27] bg-[#111110] text-[#C5A46D]">
          <FolderPlus className="h-6 w-6" strokeWidth={1.5} />
        </div>
        <div className="space-y-1.5">
          <h2 className="text-lg font-semibold text-[#F5F5F3]">Your Vault Is Empty</h2>
          <p className="text-sm text-[#9E9E98]">
            Add a movie or series folder in Settings to index local videos, or open a file directly on this device.
          </p>
        </div>
        <div className="flex flex-wrap justify-center gap-3">
          <button
            type="button"
            data-nav-item="true"
            onClick={() => onNavigate({ page: 'settings' })}
            className="inline-flex items-center gap-2 rounded bg-[#C5A46D] px-4 py-2 text-sm font-semibold text-[#111110]"
          >
            <FolderPlus className="h-4 w-4" />
            Add Media Folder
          </button>
          <button
            type="button"
            data-nav-item="true"
            onClick={() => onNavigate({ page: 'connect' })}
            className="inline-flex items-center gap-2 rounded border border-[#2A2A27] bg-[#111110] px-4 py-2 text-sm font-medium text-[#F5F5F3] hover:bg-[#242421]"
          >
            <Radio className="h-4 w-4 text-[#C5A46D]" />
            Server & Local Player
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-9">
      {cw.length > 0 && (
        <CollectionRow
          title="Continue Watching"
          subtitle="Pick up right where you paused · Klik kanan untuk hapus history"
        >
          {cw.map((item) => (
            <MediaCard
              key={`cw-${item.id}`}
              item={item}
              onSelect={handlePlay}
              onRemoveHistory={(target) => void handleRemoveHistory(target)}
              showRemainingBadge
              compact
            />
          ))}
        </CollectionRow>
      )}

      {cols.length > 0 && (
        <CollectionRow
          title="Franchise Collections"
          subtitle="Grouped sagas & series"
        >
          {cols.map((col) => {
            const cover = resolveAssetUrl(col.poster_path);
            return (
              <button
                key={`col-${col.id}`}
                type="button"
                data-nav-item="true"
                onClick={() => onNavigate({ page: 'collection', id: col.id })}
                className="group w-48 sm:w-52 shrink-0 rounded-md border border-[#2A2A27] bg-[#1A1A18] hover:bg-[#242421] hover:border-[#3A3A35] text-left overflow-hidden shadow-card transition-colors"
              >
                <div className="relative aspect-[16/10] w-full bg-[#151513] overflow-hidden">
                  {cover ? (
                    <img src={cover} alt={col.name} className="h-full w-full object-cover" loading="lazy" />
                  ) : (
                    <div className="flex h-full w-full items-center justify-center">
                      <FolderKanban className="h-7 w-7 text-[#C5A46D]" strokeWidth={1.5} />
                    </div>
                  )}
                  <span className="absolute top-2 right-2 rounded border border-[#2A2A27] bg-[#111110]/90 px-2 py-0.5 text-[11px] font-mono text-[#C5A46D]">
                    {col.item_count} {col.item_count === 1 ? 'item' : 'items'}
                  </span>
                </div>
                <div className="p-3">
                  <h3 className="text-sm font-medium text-[#F5F5F3] truncate">{col.name}</h3>
                  <p className="mt-0.5 text-[11px] uppercase tracking-wider text-[#9E9E98]">
                    {col.sort_mode} order
                  </p>
                </div>
              </button>
            );
          })}
        </CollectionRow>
      )}

      <section className="space-y-3">
        <div className="flex items-center justify-between gap-4">
          <div>
            <h2 className="text-base font-semibold tracking-tight text-[#F5F5F3]">Recently Added</h2>
            <p className="text-xs text-[#9E9E98] mt-0.5">Latest indexed videos across your libraries</p>
          </div>
          <button
            type="button"
            data-nav-item="true"
            disabled={scanning}
            onClick={() => void handleRescan()}
            className="inline-flex items-center gap-1.5 rounded border border-[#2A2A27] bg-[#1A1A18] px-3 py-1.5 text-xs font-medium text-[#F5F5F3] hover:bg-[#242421] disabled:opacity-50"
          >
            <RefreshCw className={`h-3.5 w-3.5 text-[#C5A46D] ${scanning ? 'animate-spin' : ''}`} />
            {scanning ? 'Scanning...' : 'Rescan'}
          </button>
        </div>

        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
          {groupedRecent.map((entry) =>
            entry.kind === 'series' ? (
              <MediaCard
                key={entry.key}
                item={{
                  ...entry.resumeItem,
                  title: entry.title,
                  poster_url: entry.posterUrl || entry.resumeItem.poster_url,
                  release_year: entry.releaseYear,
                }}
                topRightBadge={`${entry.episodes.length} Eps`}
                subtitleOverride={
                  entry.releaseYear
                    ? `${entry.releaseYear} · ${entry.episodes.length} Eps`
                    : `${entry.episodes.length} Episodes`
                }
                onSelect={() => setActiveSeries(entry)}
              />
            ) : (
              <MediaCard key={entry.key} item={entry.item} onSelect={handlePlay} />
            ),
          )}
        </div>
      </section>

      <SeriesDetailModal
        series={activeSeries}
        onClose={() => setActiveSeries(null)}
        onPlayEpisode={(ep) => {
          setActiveSeries(null);
          handlePlay(ep);
        }}
      />
    </div>
  );
}
