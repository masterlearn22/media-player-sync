import { Film, Play } from 'lucide-react';
import { resolveAssetUrl } from '../services/api';
import type { MediaItem } from '../types/media';
import { formatEpisodeLabel, formatRemainingMinutes, getProgressPercent } from '../utils/format';

interface MediaCardProps {
  item: MediaItem;
  onSelect: (item: MediaItem) => void;
  showRemainingBadge?: boolean;
  indexBadge?: number;
  topRightBadge?: string;
  subtitleOverride?: string;
  compact?: boolean;
}

export function MediaCard({
  item,
  onSelect,
  showRemainingBadge = false,
  indexBadge,
  topRightBadge,
  subtitleOverride,
  compact = false,
}: MediaCardProps) {
  const poster = resolveAssetUrl(item.poster_url);
  const progressPct = getProgressPercent(item);
  const remaining = formatRemainingMinutes(item);
  const badgeLabel = subtitleOverride ?? formatEpisodeLabel(item);
  const cornerRightBadge = topRightBadge ?? (showRemainingBadge ? remaining : '');

  return (
    <button
      type="button"
      data-nav-item="true"
      onClick={() => onSelect(item)}
      className={`group relative flex flex-col text-left rounded-md bg-[#1A1A18] border border-[#2A2A27] hover:bg-[#242421] hover:border-[#3A3A35] shadow-card transition-colors overflow-hidden ${
        compact ? 'w-40 sm:w-44 shrink-0' : 'w-full'
      }`}
    >
      <div className="relative aspect-[2/3] w-full bg-[#151513] overflow-hidden">
        {poster ? (
          <img
            src={poster}
            alt={item.title}
            loading="lazy"
            className="h-full w-full object-cover"
          />
        ) : (
          <div className="flex h-full w-full flex-col justify-between p-3 bg-[#171715]">
            <div className="flex items-center justify-between text-[11px] font-mono uppercase tracking-wider text-[#9E9E98]">
              <span>{badgeLabel}</span>
              <Film className="h-3.5 w-3.5 text-[#9E9E98]" strokeWidth={1.5} />
            </div>
            <div>
              <p className="text-sm font-semibold leading-snug text-[#F5F5F3] line-clamp-3">
                {item.title}
              </p>
              {item.collection_name && item.collection_name !== item.title && (
                <p className="mt-1 text-[11px] text-[#9E9E98] truncate">{item.collection_name}</p>
              )}
            </div>
            <div className="text-[10px] uppercase tracking-widest text-[#9E9E98]/80">
              {item.container_format || 'MEDIA'}
            </div>
          </div>
        )}

        {indexBadge != null && (
          <span className="absolute top-2 left-2 rounded bg-[#111110]/90 border border-[#2A2A27] px-1.5 py-0.5 text-[11px] font-mono font-medium text-[#C5A46D]">
            #{indexBadge}
          </span>
        )}

        {cornerRightBadge && (
          <span className="absolute top-2 right-2 rounded bg-[#111110]/90 border border-[#2A2A27] px-1.5 py-0.5 text-[11px] font-mono text-[#F5F5F3]">
            {cornerRightBadge}
          </span>
        )}

        <div className="pointer-events-none absolute inset-0 flex items-center justify-center bg-[#111110]/45 opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100 transition-opacity">
          <div className="flex h-11 w-11 items-center justify-center rounded-full bg-[#C5A46D] text-[#111110] shadow-card">
            <Play className="h-5 w-5 fill-current ml-0.5" />
          </div>
        </div>

        {progressPct > 0 && (
          <div className="absolute bottom-0 inset-x-0 h-1 bg-[#2A2A27]">
            <div
              className="h-full bg-[#C5A46D]"
              style={{ width: `${progressPct}%` }}
            />
          </div>
        )}
      </div>

      <div className="p-2.5">
        <h3 className="text-sm font-medium text-[#F5F5F3] truncate">{item.title}</h3>
        <div className="mt-0.5 flex items-center justify-between gap-2 text-xs text-[#9E9E98]">
          <span className="truncate">{badgeLabel}</span>
          {item.progress?.is_completed && (
            <span className="text-[10px] font-medium uppercase tracking-wider text-[#C5A46D]">
              Watched
            </span>
          )}
        </div>
      </div>
    </button>
  );
}
