import { Film, FolderKanban, Home, Library, Radio, Search, Settings, X } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { api } from '../services/api';
import type { AppRoute, Collection, MediaItem } from '../types/media';
import { formatEpisodeLabel } from '../utils/format';

interface CommandPaletteProps {
  open: boolean;
  onClose: () => void;
  onNavigate: (route: AppRoute) => void;
}

type PaletteEntry =
  | { kind: 'media'; item: MediaItem }
  | { kind: 'collection'; item: Collection }
  | { kind: 'route'; label: string; hint: string; route: AppRoute; icon: 'home' | 'library' | 'settings' | 'connect' };

export function CommandPalette({ open, onClose, onNavigate }: CommandPaletteProps) {
  const [query, setQuery] = useState('');
  const [mediaHits, setMediaHits] = useState<MediaItem[]>([]);
  const [collectionHits, setCollectionHits] = useState<Collection[]>([]);
  const [loading, setLoading] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!open) return;
    setQuery('');
    setMediaHits([]);
    setCollectionHits([]);
    setActiveIndex(0);
    const timer = window.setTimeout(() => inputRef.current?.focus(), 20);
    return () => window.clearTimeout(timer);
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const trimmed = query.trim();
    if (!trimmed) {
      setMediaHits([]);
      setCollectionHits([]);
      return;
    }

    let cancelled = false;
    setLoading(true);
    const timer = window.setTimeout(async () => {
      try {
        const res = await api.search(trimmed);
        if (!cancelled) {
          setMediaHits(res.media || []);
          setCollectionHits(res.collections || []);
          setActiveIndex(0);
        }
      } catch {
        if (!cancelled) {
          setMediaHits([]);
          setCollectionHits([]);
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    }, 140);

    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [query, open]);

  const entries: PaletteEntry[] = useMemo(() => {
    if (!query.trim()) {
      return [
        { kind: 'route', label: 'Home Dashboard', hint: 'Continue watching & collections', route: { page: 'home' }, icon: 'home' },
        { kind: 'route', label: 'Full Library', hint: 'Browse all movies and series', route: { page: 'library' }, icon: 'library' },
        { kind: 'route', label: 'Server & Remote', hint: 'LAN IP connect, remote control & offline files', route: { page: 'connect' }, icon: 'connect' },
        { kind: 'route', label: 'Settings', hint: 'Folders, scanner, TMDB & LAN info', route: { page: 'settings' }, icon: 'settings' },
      ];
    }
    const list: PaletteEntry[] = [];
    for (const c of collectionHits) {
      list.push({ kind: 'collection', item: c });
    }
    for (const m of mediaHits) {
      list.push({ kind: 'media', item: m });
    }
    return list;
  }, [query, collectionHits, mediaHits]);

  const activateEntry = (entry: PaletteEntry) => {
    onClose();
    if (entry.kind === 'route') {
      onNavigate(entry.route);
    } else if (entry.kind === 'collection') {
      onNavigate({ page: 'collection', id: entry.item.id });
    } else {
      onNavigate({
        page: 'player',
        mediaId: entry.item.id,
        startAt: entry.item.progress?.position_sec || 0,
      });
    }
  };

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/75 px-4 pt-[12vh]"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className="w-full max-w-xl rounded-lg border border-[#2A2A27] bg-[#1A1A18] shadow-modal overflow-hidden"
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            onClose();
          } else if (e.key === 'ArrowDown') {
            e.preventDefault();
            setActiveIndex((prev) => (entries.length ? (prev + 1) % entries.length : 0));
          } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setActiveIndex((prev) => (entries.length ? (prev - 1 + entries.length) % entries.length : 0));
          } else if (e.key === 'Enter' && entries[activeIndex]) {
            e.preventDefault();
            activateEntry(entries[activeIndex]);
          }
        }}
      >
        <div className="flex items-center gap-3 border-b border-[#2A2A27] px-4 py-3">
          <Search className="h-4 w-4 text-[#9E9E98] shrink-0" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search movies, episodes, collections..."
            className="w-full bg-transparent text-sm text-[#F5F5F3] placeholder:text-[#9E9E98] focus:outline-none"
          />
          <button
            type="button"
            onClick={onClose}
            aria-label="Close search"
            className="rounded p-1 text-[#9E9E98] hover:bg-[#242421] hover:text-[#F5F5F3]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="max-h-80 overflow-y-auto p-2 space-y-1">
          {loading && (
            <div className="px-3 py-4 text-xs text-[#9E9E98]">Searching library...</div>
          )}

          {!loading && entries.length === 0 && (
            <div className="px-3 py-6 text-center text-xs text-[#9E9E98]">
              No matches found for "{query}"
            </div>
          )}

          {!loading &&
            entries.map((entry, idx) => {
              const selected = idx === activeIndex;
              const baseClass = `w-full flex items-center justify-between gap-3 rounded-md px-3 py-2.5 text-left text-sm transition-colors border ${
                selected
                  ? 'bg-[#242421] border-[#C5A46D] text-[#F5F5F3]'
                  : 'border-transparent text-[#F5F5F3] hover:bg-[#242421]'
              }`;

              if (entry.kind === 'route') {
                const Icon =
                  entry.icon === 'home'
                    ? Home
                    : entry.icon === 'library'
                    ? Library
                    : entry.icon === 'connect'
                    ? Radio
                    : Settings;
                return (
                  <button
                    key={entry.label}
                    type="button"
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={() => activateEntry(entry)}
                    className={baseClass}
                  >
                    <span className="flex items-center gap-2.5">
                      <Icon className="h-4 w-4 text-[#C5A46D]" strokeWidth={1.5} />
                      <span className="font-medium">{entry.label}</span>
                    </span>
                    <span className="text-xs text-[#9E9E98]">{entry.hint}</span>
                  </button>
                );
              }

              if (entry.kind === 'collection') {
                return (
                  <button
                    key={`col-${entry.item.id}`}
                    type="button"
                    onMouseEnter={() => setActiveIndex(idx)}
                    onClick={() => activateEntry(entry)}
                    className={baseClass}
                  >
                    <span className="flex items-center gap-2.5 min-w-0">
                      <FolderKanban className="h-4 w-4 text-[#C5A46D] shrink-0" strokeWidth={1.5} />
                      <span className="truncate font-medium">{entry.item.name}</span>
                    </span>
                    <span className="text-xs font-mono text-[#9E9E98] shrink-0">
                      Collection ({entry.item.item_count})
                    </span>
                  </button>
                );
              }

              return (
                <button
                  key={`media-${entry.item.id}`}
                  type="button"
                  onMouseEnter={() => setActiveIndex(idx)}
                  onClick={() => activateEntry(entry)}
                  className={baseClass}
                >
                  <span className="flex items-center gap-2.5 min-w-0">
                    <Film className="h-4 w-4 text-[#9E9E98] shrink-0" strokeWidth={1.5} />
                    <span className="truncate font-medium">{entry.item.title}</span>
                  </span>
                  <span className="text-xs font-mono text-[#9E9E98] shrink-0">
                    {formatEpisodeLabel(entry.item)}
                  </span>
                </button>
              );
            })}
        </div>

        <div className="flex items-center justify-between border-t border-[#2A2A27] bg-[#151513] px-4 py-2 text-[11px] text-[#9E9E98]">
          <span>Arrow keys to navigate</span>
          <span>Enter to open · Esc to close</span>
        </div>
      </div>
    </div>
  );
}
