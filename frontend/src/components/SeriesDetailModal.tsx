import { CheckCircle2, Film, Play, X } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { resolveAssetUrl } from '../services/api';
import type { MediaItem } from '../types/media';
import { formatBytes, formatEpisodeLabel, formatTime, getProgressPercent } from '../utils/format';
import type { SeriesGroup } from '../utils/groupMedia';

interface SeriesDetailModalProps {
  series: SeriesGroup | null;
  onClose: () => void;
  onPlayEpisode: (item: MediaItem) => void;
}

export function SeriesDetailModal({ series, onClose, onPlayEpisode }: SeriesDetailModalProps) {
  const seasons = useMemo(() => {
    if (!series) return [];
    const set = new Set<number>();
    for (const ep of series.episodes) {
      set.add(ep.season_number ?? 1);
    }
    return Array.from(set).sort((a, b) => a - b);
  }, [series]);

  const [selectedSeason, setSelectedSeason] = useState<number>(seasons[0] ?? 1);

  useEffect(() => {
    if (seasons.length > 0) {
      setSelectedSeason(series?.resumeItem.season_number ?? seasons[0]);
    }
  }, [series, seasons]);

  useEffect(() => {
    if (!series) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [series, onClose]);

  if (!series) return null;

  const visibleEpisodes =
    seasons.length <= 1
      ? series.episodes
      : series.episodes.filter((ep) => (ep.season_number ?? 1) === selectedSeason);

  const poster = resolveAssetUrl(series.posterUrl);
  const completedCount = series.episodes.filter((ep) => ep.progress?.is_completed).length;
  const resumeLabel = formatEpisodeLabel(series.resumeItem);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/80 p-3 sm:p-6"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="flex max-h-[90vh] w-full max-w-4xl flex-col overflow-hidden rounded-lg border border-[#2A2A27] bg-[#111110] shadow-modal">
        {/* Series Hero Header */}
        <div className="relative flex flex-col sm:flex-row gap-5 border-b border-[#2A2A27] bg-[#1A1A18] p-5 sm:p-6">
          <button
            type="button"
            onClick={onClose}
            aria-label="Close series detail"
            className="absolute top-4 right-4 flex h-8 w-8 items-center justify-center rounded border border-[#2A2A27] bg-[#111110] text-[#9E9E98] hover:border-[#C5A46D] hover:text-[#F5F5F3]"
          >
            <X className="h-4 w-4" />
          </button>

          <div className="w-28 sm:w-36 shrink-0 overflow-hidden rounded-md border border-[#2A2A27] bg-[#151513] aspect-[2/3]">
            {poster ? (
              <img src={poster} alt={series.title} className="h-full w-full object-cover" />
            ) : (
              <div className="flex h-full w-full items-center justify-center text-[#9E9E98]">
                <Film className="h-8 w-8" strokeWidth={1.5} />
              </div>
            )}
          </div>

          <div className="flex flex-1 flex-col justify-between gap-3 pr-8">
            <div>
              <div className="flex flex-wrap items-center gap-2 text-xs font-mono text-[#C5A46D]">
                <span>SERIES</span>
                {series.releaseYear && <span>· {series.releaseYear}</span>}
                <span>
                  · {seasons.length} {seasons.length === 1 ? 'Season' : 'Seasons'} ·{' '}
                  {series.episodes.length} {series.episodes.length === 1 ? 'Episode' : 'Episodes'}
                </span>
                {completedCount > 0 && (
                  <span className="text-[#9E9E98]">
                    ({completedCount}/{series.episodes.length} watched)
                  </span>
                )}
              </div>

              <h2 className="mt-1 text-xl sm:text-2xl font-semibold text-[#F5F5F3]">
                {series.title}
              </h2>

              {series.overview && (
                <p className="mt-2 text-xs sm:text-sm leading-relaxed text-[#9E9E98] line-clamp-3">
                  {series.overview}
                </p>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-3 pt-1">
              <button
                type="button"
                data-nav-item="true"
                onClick={() => onPlayEpisode(series.resumeItem)}
                className="inline-flex items-center gap-2 rounded bg-[#C5A46D] px-4 py-2 text-xs sm:text-sm font-semibold text-[#111110] hover:bg-[#d3b47f]"
              >
                <Play className="h-4 w-4 fill-current" />
                <span>
                  {series.resumeItem.progress && !series.resumeItem.progress.is_completed
                    ? `Resume ${resumeLabel}`
                    : `Play ${resumeLabel}`}
                </span>
              </button>

              {seasons.length > 1 && (
                <div className="flex flex-wrap gap-1 rounded border border-[#2A2A27] bg-[#111110] p-0.5">
                  {seasons.map((s) => (
                    <button
                      key={s}
                      type="button"
                      onClick={() => setSelectedSeason(s)}
                      className={`rounded px-2.5 py-1 text-xs font-medium ${
                        selectedSeason === s
                          ? 'bg-[#C5A46D] text-[#111110]'
                          : 'text-[#9E9E98] hover:text-[#F5F5F3]'
                      }`}
                    >
                      Season {s}
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>

        {/* Episodes List */}
        <div className="flex-1 overflow-y-auto p-4 sm:p-5 space-y-2">
          {visibleEpisodes.map((ep) => {
            const pct = getProgressPercent(ep);
            const epLabel = formatEpisodeLabel(ep);
            const epPoster = resolveAssetUrl(ep.poster_url) || poster;
            const isDone = Boolean(ep.progress?.is_completed);

            return (
              <button
                key={ep.id}
                type="button"
                data-nav-item="true"
                onClick={() => onPlayEpisode(ep)}
                className="group flex w-full items-center justify-between gap-3 rounded-md border border-[#2A2A27] bg-[#1A1A18] p-2.5 text-left hover:bg-[#242421] hover:border-[#3A3A35] transition-colors"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <div className="relative h-14 w-10 shrink-0 overflow-hidden rounded border border-[#2A2A27] bg-[#111110]">
                    {epPoster ? (
                      <img
                        src={epPoster}
                        alt={epLabel}
                        loading="lazy"
                        className="h-full w-full object-cover"
                      />
                    ) : (
                      <div className="flex h-full w-full items-center justify-center text-[#9E9E98]">
                        <Film className="h-4 w-4" />
                      </div>
                    )}
                    {pct > 0 && (
                      <div className="absolute bottom-0 inset-x-0 h-1 bg-[#2A2A27]">
                        <div className="h-full bg-[#C5A46D]" style={{ width: `${pct}%` }} />
                      </div>
                    )}
                  </div>

                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="rounded border border-[#2A2A27] bg-[#111110] px-1.5 py-0.5 text-[11px] font-mono font-semibold text-[#C5A46D]">
                        {epLabel}
                      </span>
                      <span className="text-sm font-medium text-[#F5F5F3] truncate">
                        {ep.title} — Episode {ep.episode_number ?? ''}
                      </span>
                      {isDone && <CheckCircle2 className="h-3.5 w-3.5 text-[#C5A46D] shrink-0" />}
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-[#9E9E98]">
                      <span>{ep.container_format.toUpperCase()}</span>
                      <span>· {formatBytes(ep.file_size_bytes)}</span>
                      {ep.duration_sec > 0 && <span>· {formatTime(ep.duration_sec)}</span>}
                      {ep.progress && !ep.progress.is_completed && ep.progress.position_sec > 0 && (
                        <span className="text-[#C5A46D]">
                          · Resume at {formatTime(ep.progress.position_sec)}
                        </span>
                      )}
                    </div>
                  </div>
                </div>

                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-[#2A2A27] bg-[#111110] text-[#F5F5F3] group-hover:bg-[#C5A46D] group-hover:text-[#111110] group-hover:border-[#C5A46D] transition-colors">
                  <Play className="h-3.5 w-3.5 fill-current ml-0.5" />
                </span>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}
