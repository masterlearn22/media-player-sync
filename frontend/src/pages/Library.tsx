import { Search } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { MediaCard } from '../components/MediaCard';
import { SeriesDetailModal } from '../components/SeriesDetailModal';
import { api } from '../services/api';
import type { AppRoute, Library as LibraryModel, MediaItem } from '../types/media';
import { groupMediaItems, type SeriesGroup } from '../utils/groupMedia';

interface LibraryProps {
  onNavigate: (route: AppRoute) => void;
}

export function Library({ onNavigate }: LibraryProps) {
  const [items, setItems] = useState<MediaItem[]>([]);
  const [libraries, setLibraries] = useState<LibraryModel[]>([]);
  const [mediaType, setMediaType] = useState<'all' | 'movies' | 'series'>('all');
  const [libraryId, setLibraryId] = useState<number>(0);
  const [query, setQuery] = useState('');
  const [activeSeries, setActiveSeries] = useState<SeriesGroup | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [libs, media] = await Promise.all([
        api.listLibraries(),
        api.listMedia({
          libraryId: libraryId || undefined,
          type: mediaType === 'all' ? undefined : mediaType,
          q: query.trim() || undefined,
        }),
      ]);
      setLibraries(libs);
      setItems(media);
    } catch {
      setItems([]);
    } finally {
      setLoading(false);
    }
  }, [libraryId, mediaType, query]);

  useEffect(() => {
    const t = window.setTimeout(() => void load(), 120);
    return () => window.clearTimeout(t);
  }, [load]);

  const groupedEntries = useMemo(() => groupMediaItems(items), [items]);

  const playMedia = (selected: MediaItem) =>
    onNavigate({
      page: 'player',
      mediaId: selected.id,
      startAt:
        selected.progress && !selected.progress.is_completed ? selected.progress.position_sec : 0,
    });

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-b border-[#2A2A27] pb-4">
        <div>
          <h1 className="text-xl font-semibold text-[#F5F5F3]">Media Library</h1>
          <p className="text-xs text-[#9E9E98] mt-0.5">
            {groupedEntries.length} {groupedEntries.length === 1 ? 'title' : 'titles'} available
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex rounded border border-[#2A2A27] bg-[#1A1A18] p-0.5">
            {(['all', 'movies', 'series'] as const).map((tab) => (
              <button
                key={tab}
                type="button"
                data-nav-item="true"
                onClick={() => setMediaType(tab)}
                className={`rounded px-3 py-1 text-xs font-medium capitalize transition-colors ${
                  mediaType === tab
                    ? 'bg-[#C5A46D] text-[#111110]'
                    : 'text-[#9E9E98] hover:text-[#F5F5F3]'
                }`}
              >
                {tab}
              </button>
            ))}
          </div>

          {libraries.length > 1 && (
            <select
              value={libraryId}
              onChange={(e) => setLibraryId(Number(e.target.value))}
              className="rounded border border-[#2A2A27] bg-[#1A1A18] px-3 py-1.5 text-xs text-[#F5F5F3]"
            >
              <option value={0}>All Folders</option>
              {libraries.map((lib) => (
                <option key={lib.id} value={lib.id}>
                  {lib.name}
                </option>
              ))}
            </select>
          )}

          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-[#9E9E98]" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter titles..."
              className="w-44 sm:w-56 rounded border border-[#2A2A27] bg-[#1A1A18] pl-8 pr-3 py-1.5 text-xs text-[#F5F5F3] placeholder:text-[#9E9E98]"
            />
          </div>
        </div>
      </div>

      {loading ? (
        <div className="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-6 gap-4">
          {Array.from({ length: 12 }).map((_, i) => (
            <div key={i} className="aspect-[2/3] rounded-md border border-[#2A2A27] bg-[#1A1A18]" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-8 text-center text-sm text-[#9E9E98]">
          No media items match the current filter.
        </div>
      ) : (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
          {groupedEntries.map((entry) =>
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
              <MediaCard key={entry.key} item={entry.item} onSelect={playMedia} />
            ),
          )}
        </div>
      )}

      <SeriesDetailModal
        series={activeSeries}
        onClose={() => setActiveSeries(null)}
        onPlayEpisode={(ep) => {
          setActiveSeries(null);
          playMedia(ep);
        }}
      />
    </div>
  );
}
