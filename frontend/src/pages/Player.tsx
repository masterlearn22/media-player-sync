import { ArrowLeft } from 'lucide-react';
import { useEffect, useState } from 'react';
import { VideoPlayer } from '../components/VideoPlayer';
import { api } from '../services/api';
import type { AppRoute, LocalMediaFile, MediaDetail } from '../types/media';

interface PlayerProps {
  mediaId: number;
  startAt?: number;
  localFile?: LocalMediaFile;
  onExit: () => void;
  onNavigate: (route: AppRoute) => void;
}

export function Player({ mediaId, startAt = 0, localFile, onExit, onNavigate }: PlayerProps) {
  const [detail, setDetail] = useState<MediaDetail | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    if (localFile) return;
    let cancelled = false;
    setDetail(null);
    setError('');
    api
      .getMediaDetail(mediaId)
      .then((res) => {
        if (!cancelled) setDetail(res);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : 'Failed to load media');
      });
    return () => {
      cancelled = true;
    };
  }, [mediaId, localFile]);

  if (localFile) {
    return (
      <VideoPlayer
        key={localFile.objectUrl}
        localFile={localFile}
        initialStartSec={0}
        onExit={onExit}
        onSelectMedia={() => {}}
      />
    );
  }

  if (error) {
    return (
      <div className="mx-auto max-w-md rounded-md border border-[#2A2A27] bg-[#1A1A18] p-6 text-center space-y-4">
        <p className="text-sm text-[#F5F5F3]">{error}</p>
        <button
          type="button"
          onClick={onExit}
          className="inline-flex items-center gap-2 rounded bg-[#C5A46D] px-4 py-2 text-xs font-semibold text-[#111110]"
        >
          <ArrowLeft className="h-4 w-4" />
          Back
        </button>
      </div>
    );
  }

  if (!detail) {
    return (
      <div className="fixed inset-0 z-40 flex items-center justify-center bg-black text-sm text-[#9E9E98]">
        Loading playback stream...
      </div>
    );
  }

  return (
    <VideoPlayer
      key={detail.media.id}
      detail={detail}
      initialStartSec={startAt}
      onExit={onExit}
      onSelectMedia={(next) =>
        onNavigate({
          page: 'player',
          mediaId: next.id,
          startAt: next.progress && !next.progress.is_completed ? next.progress.position_sec : 0,
        })
      }
    />
  );
}
