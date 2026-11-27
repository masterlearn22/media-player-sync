import { ArrowDown, ArrowLeft, ArrowUp, Film, GripVertical, LayoutGrid, ListOrdered, Play } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { MediaCard } from '../components/MediaCard';
import { api, resolveAssetUrl } from '../services/api';
import type { AppRoute, CollectionDetail as CollectionDetailModel, MediaItem } from '../types/media';
import { formatBytes, formatEpisodeLabel } from '../utils/format';

interface CollectionDetailProps {
  collectionId: number;
  onNavigate: (route: AppRoute) => void;
}

export function CollectionDetail({ collectionId, onNavigate }: CollectionDetailProps) {
  const [detail, setDetail] = useState<CollectionDetailModel | null>(null);
  const [sortMode, setSortMode] = useState<'release' | 'chronological' | 'alphabetical'>('release');
  const [editOrder, setEditOrder] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [dragIndex, setDragIndex] = useState<number | null>(null);

  const load = useCallback(
    async (modeOverride?: string) => {
      setLoading(true);
      try {
        const res = await api.getCollectionDetail(collectionId, modeOverride);
        setDetail(res);
        if (!modeOverride) {
          setSortMode(res.collection.sort_mode);
        }
      } finally {
        setLoading(false);
      }
    },
    [collectionId],
  );

  useEffect(() => {
    void load();
  }, [load]);

  const persistOrder = async (
    nextMode: 'release' | 'chronological' | 'alphabetical',
    nextItems: MediaItem[],
  ) => {
    setSaving(true);
    try {
      const payload = nextItems.map((item, idx) => ({
        media_id: item.id,
        chronological_order: idx + 1,
      }));
      const updated = await api.updateCollectionOrder(collectionId, nextMode, payload);
      setDetail(updated);
      setSortMode(updated.collection.sort_mode);
    } finally {
      setSaving(false);
    }
  };

  const handleSortSwitch = async (mode: 'release' | 'chronological' | 'alphabetical') => {
    setSortMode(mode);
    const updated = await api.updateCollectionOrder(collectionId, mode, []);
    setDetail(updated);
  };

  const moveItem = async (fromIdx: number, toIdx: number) => {
    if (!detail) return;
    if (toIdx < 0 || toIdx >= detail.items.length || fromIdx === toIdx) return;

    const next = [...detail.items];
    const [moved] = next.splice(fromIdx, 1);
    next.splice(toIdx, 0, moved);

    setDetail({ ...detail, items: next });
    await persistOrder('chronological', next);
  };

  if (loading || !detail) {
    return (
      <div className="space-y-4 py-4">
        <div className="h-8 w-56 rounded bg-[#1A1A18]" />
        <div className="grid grid-cols-2 sm:grid-cols-4 md:grid-cols-6 gap-4">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="aspect-[2/3] rounded-md border border-[#2A2A27] bg-[#1A1A18]" />
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-b border-[#2A2A27] pb-4">
        <div className="flex items-center gap-3">
          <button
            type="button"
            data-nav-item="true"
            onClick={() => onNavigate({ page: 'home' })}
            className="flex h-9 w-9 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:bg-[#242421]"
          >
            <ArrowLeft className="h-4 w-4" />
          </button>
          <div>
            <h1 className="text-xl font-semibold text-[#F5F5F3]">{detail.collection.name}</h1>
            <p className="text-xs text-[#9E9E98]">
              {detail.items.length} {detail.items.length === 1 ? 'item' : 'items'}
              {saving ? ' · Saving order...' : ''}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {sortMode === 'chronological' && (
            <>
              <button
                type="button"
                disabled={saving}
                onClick={async () => {
                  setSaving(true);
                  try {
                    const updated = await api.autoOrderCollection(collectionId);
                    setDetail(updated);
                  } finally {
                    setSaving(false);
                  }
                }}
                className="inline-flex items-center gap-1.5 rounded border border-[#2A2A27] bg-[#1A1A18] px-3 py-1.5 text-xs font-medium text-[#F5F5F3] hover:border-[#C5A46D] disabled:opacity-50"
              >
                <ListOrdered className="h-3.5 w-3.5 text-[#C5A46D]" />
                Auto-Order #
              </button>
              <button
                type="button"
                onClick={() => setEditOrder((prev) => !prev)}
                className={`inline-flex items-center gap-1.5 rounded border px-3 py-1.5 text-xs font-medium transition-colors ${
                  editOrder
                    ? 'border-[#C5A46D] bg-[#242421] text-[#C5A46D]'
                    : 'border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:border-[#C5A46D]'
                }`}
              >
                <LayoutGrid className="h-3.5 w-3.5" />
                {editOrder ? 'Poster Grid' : 'Edit Order'}
              </button>
            </>
          )}

          <div className="flex rounded border border-[#2A2A27] bg-[#1A1A18] p-0.5">
            {(
              [
                { id: 'release', label: 'Release Order' },
                { id: 'chronological', label: 'Chronological' },
                { id: 'alphabetical', label: 'A–Z' },
              ] as const
            ).map((opt) => (
              <button
                key={opt.id}
                type="button"
                data-nav-item="true"
                onClick={() => {
                  if (opt.id !== 'chronological') setEditOrder(false);
                  void handleSortSwitch(opt.id);
                }}
                className={`rounded px-3 py-1.5 text-xs font-medium transition-colors ${
                  sortMode === opt.id
                    ? 'bg-[#C5A46D] text-[#111110]'
                    : 'text-[#9E9E98] hover:text-[#F5F5F3]'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>
      </div>

      {sortMode === 'chronological' && editOrder ? (
        <div className="space-y-2.5">
          <p className="text-xs text-[#9E9E98]">
            Drag rows or use the arrow buttons to arrange your custom chronological watch order.
          </p>
          {detail.items.map((item, idx) => (
            <div
              key={item.id}
              draggable
              onDragStart={() => setDragIndex(idx)}
              onDragOver={(e) => e.preventDefault()}
              onDrop={() => {
                if (dragIndex !== null) {
                  void moveItem(dragIndex, idx);
                }
                setDragIndex(null);
              }}
              className="flex items-center justify-between gap-3 rounded-md border border-[#2A2A27] bg-[#1A1A18] px-3 py-2.5 hover:bg-[#242421]"
            >
              <div className="flex items-center gap-3 min-w-0">
                <GripVertical className="h-4 w-4 text-[#9E9E98] shrink-0 cursor-grab" />
                <span className="w-7 text-xs font-mono font-semibold text-[#C5A46D] shrink-0">
                  #{idx + 1}
                </span>
                <div className="h-12 w-8 shrink-0 overflow-hidden rounded border border-[#2A2A27] bg-[#111110]">
                  {item.poster_url ? (
                    <img
                      src={resolveAssetUrl(item.poster_url)}
                      alt={item.title}
                      loading="lazy"
                      className="h-full w-full object-cover"
                    />
                  ) : (
                    <div className="flex h-full w-full items-center justify-center text-[#9E9E98]">
                      <Film className="h-3.5 w-3.5" />
                    </div>
                  )}
                </div>
                <div className="min-w-0">
                  <div className="text-sm font-medium text-[#F5F5F3] truncate">{item.title}</div>
                  <div className="text-xs text-[#9E9E98]">
                    {formatEpisodeLabel(item)} · {formatBytes(item.file_size_bytes)}
                  </div>
                </div>
              </div>

              <div className="flex items-center gap-1.5 shrink-0">
                <button
                  type="button"
                  disabled={idx === 0}
                  onClick={() => void moveItem(idx, idx - 1)}
                  aria-label="Move up"
                  className="flex h-8 w-8 items-center justify-center rounded border border-[#2A2A27] bg-[#111110] text-[#F5F5F3] hover:border-[#C5A46D] disabled:opacity-30"
                >
                  <ArrowUp className="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  disabled={idx === detail.items.length - 1}
                  onClick={() => void moveItem(idx, idx + 1)}
                  aria-label="Move down"
                  className="flex h-8 w-8 items-center justify-center rounded border border-[#2A2A27] bg-[#111110] text-[#F5F5F3] hover:border-[#C5A46D] disabled:opacity-30"
                >
                  <ArrowDown className="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  data-nav-item="true"
                  onClick={() =>
                    onNavigate({
                      page: 'player',
                      mediaId: item.id,
                      startAt: item.progress?.position_sec || 0,
                    })
                  }
                  className="ml-1 flex items-center gap-1.5 rounded bg-[#C5A46D] px-3 py-1.5 text-xs font-semibold text-[#111110]"
                >
                  <Play className="h-3.5 w-3.5 fill-current" />
                  Play
                </button>
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4">
          {detail.items.map((item, idx) => (
            <MediaCard
              key={item.id}
              item={item}
              indexBadge={idx + 1}
              onSelect={(selected) =>
                onNavigate({
                  page: 'player',
                  mediaId: selected.id,
                  startAt: selected.progress?.position_sec || 0,
                })
              }
            />
          ))}
        </div>
      )}
    </div>
  );
}
