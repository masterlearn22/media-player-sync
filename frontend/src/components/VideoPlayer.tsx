import {
  ArrowLeft,
  Captions,
  Check,
  Maximize,
  Minimize,
  Pause,
  Play,
  RotateCcw,
  RotateCw,
  SkipForward,
  Users,
  Volume2,
  VolumeX,
} from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { usePlatform } from '../hooks/usePlatform';
import { useSyncSocket } from '../hooks/useSyncSocket';
import { api, buildStreamUrl, resolveAssetUrl } from '../services/api';
import type { LocalMediaFile, MediaDetail, MediaItem, SyncMessage } from '../types/media';
import { formatEpisodeLabel, formatTime } from '../utils/format';

interface VideoPlayerProps {
  detail?: MediaDetail;
  localFile?: LocalMediaFile;
  initialStartSec?: number;
  onExit: () => void;
  onSelectMedia: (item: MediaItem) => void;
}

const SPEEDS = [0.75, 1, 1.25, 1.5, 2];

export function VideoPlayer({
  detail,
  localFile,
  initialStartSec = 0,
  onExit,
  onSelectMedia,
}: VideoPlayerProps) {
  const {
    isDesktop,
    isMobile,
    toggleDesktopFullscreen,
    setDesktopFullscreen,
    isDesktopFullscreen,
  } = usePlatform();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const hideTimerRef = useRef<number | undefined>(undefined);
  const toastTimerRef = useRef<number | undefined>(undefined);
  const suppressBroadcastRef = useRef(false);

  const media = detail?.media;
  const isRemux = Boolean(detail?.needs_remux);
  const resumeBase = initialStartSec > 0 ? initialStartSec : media?.progress?.position_sec || 0;

  const [remuxStartOffset, setRemuxStartOffset] = useState<number>(isRemux ? resumeBase : 0);
  const [playing, setPlaying] = useState(false);
  const [currentTime, setCurrentTime] = useState(resumeBase);
  const [duration, setDuration] = useState(media?.duration_sec || 0);
  const [volume, setVolume] = useState(1);
  const [muted, setMuted] = useState(false);
  const [playbackRate, setPlaybackRate] = useState(1);
  const [activeSubIndex, setActiveSubIndex] = useState<number>(() =>
    detail?.subtitles && detail.subtitles.length > 0 ? 0 : -1,
  );
  const [controlsVisible, setControlsVisible] = useState(true);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [syncOpen, setSyncOpen] = useState(false);
  const [roomInput, setRoomInput] = useState(() => localStorage.getItem('cinevault_room') || 'ROOM-101');
  const [activeRoom, setActiveRoom] = useState(() => localStorage.getItem('cinevault_room') || 'ROOM-101');
  const [syncEnabled, setSyncEnabled] = useState(() => Boolean(localStorage.getItem('cinevault_sync_enabled')));
  const [toast, setToast] = useState<string>('');

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    if (toastTimerRef.current) window.clearTimeout(toastTimerRef.current);
    toastTimerRef.current = window.setTimeout(() => {
      setToast((prev) => (prev === msg ? '' : prev));
    }, 2000);
  }, []);

  const streamSrc = useMemo(() => {
    if (localFile) return localFile.objectUrl;
    if (!media) return '';
    return buildStreamUrl(media.id, {
      remux: isRemux,
      startSec: isRemux ? remuxStartOffset : 0,
    });
  }, [localFile, media, isRemux, remuxStartOffset]);

  const effectiveTime = isRemux ? remuxStartOffset + currentTime : currentTime;
  const effectiveTimeRef = useRef(effectiveTime);
  effectiveTimeRef.current = effectiveTime;
  const volumeRef = useRef(volume);
  volumeRef.current = volume;

  const saveCurrentProgress = useCallback(
    async (pos?: number, dur?: number) => {
      if (!media || localFile) return;
      const p = pos ?? effectiveTime;
      const d = dur ?? (duration || media.duration_sec || 0);
      if (p <= 0) return;
      try {
        await api.saveProgress(media.id, p, d);
      } catch {
        // best-effort progress persistence
      }
    },
    [media, localFile, effectiveTime, duration],
  );

  const cycleSubtitles = useCallback(() => {
    const subs = detail?.subtitles ?? [];
    if (subs.length === 0) {
      showToast('No subtitles available');
      return;
    }
    setActiveSubIndex((prev) => {
      const next = prev + 1 >= subs.length ? -1 : prev + 1;
      showToast(next === -1 ? 'Subtitles: Off' : `Subtitle: ${subs[next].label}`);
      return next;
    });
  }, [detail?.subtitles, showToast]);

  const seekTo = useCallback(
    (targetSec: number, broadcast = true) => {
      const v = videoRef.current;
      const maxDur = duration || media?.duration_sec || targetSec;
      const clamped = Math.max(0, maxDur > 0 ? Math.min(targetSec, maxDur) : targetSec);

      if (isRemux) {
        setRemuxStartOffset(clamped);
        setCurrentTime(0);
      } else if (v) {
        v.currentTime = clamped;
        setCurrentTime(clamped);
      }

      if (broadcast && syncEnabled && media) {
        syncSocketRef.current?.({
          type: 'SEEK',
          media_id: media.id,
          title: media.title,
          position: clamped,
          duration: maxDur,
          is_playing: !v?.paused,
        });
      }
    },
    [duration, isRemux, media, syncEnabled],
  );

  const syncSocketRef = useRef<
    ((msg: Omit<SyncMessage, 'room' | 'sender_id' | 'device' | 'timestamp'>) => boolean) | null
  >(null);

  const handleIncomingSync = useCallback(
    (msg: SyncMessage) => {
      const v = videoRef.current;
      if (!v) return;

      const withSuppressed = (fn: () => void) => {
        suppressBroadcastRef.current = true;
        fn();
        window.setTimeout(() => {
          suppressBroadcastRef.current = false;
        }, 120);
      };

      if (msg.type === 'PLAY') {
        withSuppressed(() => {
          if (typeof msg.position === 'number' && Math.abs(effectiveTime - msg.position) > 0.4) {
            seekTo(msg.position, false);
          }
          void v.play().catch(() => {});
        });
        showToast('Watch-Party: Play');
      } else if (msg.type === 'PAUSE') {
        withSuppressed(() => {
          v.pause();
          if (typeof msg.position === 'number' && Math.abs(effectiveTime - msg.position) > 0.4) {
            seekTo(msg.position, false);
          }
        });
        showToast('Watch-Party: Pause');
      } else if (msg.type === 'SEEK' && typeof msg.position === 'number') {
        withSuppressed(() => seekTo(msg.position ?? 0, false));
        showToast(`Synced to ${formatTime(msg.position)}`);
      } else if (msg.type === 'SYNC_STATE' && typeof msg.position === 'number') {
        withSuppressed(() => {
          if (Math.abs(effectiveTime - (msg.position ?? 0)) > 0.6) {
            seekTo(msg.position ?? 0, false);
          }
          if (msg.is_playing) {
            void v.play().catch(() => {});
          } else {
            v.pause();
          }
        });
      } else if (msg.type === 'CHANGE_MEDIA' && msg.media_id && media && msg.media_id !== media.id) {
        const target = detail?.related?.find((r) => r.id === msg.media_id);
        if (target) onSelectMedia(target);
      } else if (msg.type === 'REMOTE_COMMAND') {
        switch (msg.command) {
          case 'PLAY_PAUSE':
            if (v.paused) {
              void v.play().catch(() => {});
            } else {
              v.pause();
            }
            break;
          case 'PLAY':
            void v.play().catch(() => {});
            break;
          case 'PAUSE':
            v.pause();
            break;
          case 'SEEK_REL':
            seekTo(effectiveTime + (msg.value ?? 0), true);
            break;
          case 'SEEK_ABS':
            seekTo(msg.value ?? 0, true);
            break;
          case 'VOLUME': {
            const nextVol = Math.max(0, Math.min(1, msg.value ?? 1));
            v.volume = nextVol;
            v.muted = nextVol === 0;
            setVolume(nextVol);
            setMuted(v.muted);
            break;
          }
          case 'MUTE':
            v.muted = !v.muted;
            setMuted(v.muted);
            break;
          case 'CYCLE_SUBTITLE':
            cycleSubtitles();
            break;
          case 'FULLSCREEN':
            void toggleFullscreen();
            break;
          case 'STATUS_REQUEST':
            if (media) {
              syncSocketRef.current?.({
                type: 'SYNC_STATE',
                media_id: media.id,
                title: media.title,
                position: effectiveTime,
                duration: duration || media.duration_sec || 0,
                is_playing: !v.paused,
              });
            }
            break;
        }
      }
    },
    [cycleSubtitles, detail?.related, duration, effectiveTime, media, onSelectMedia, seekTo, showToast],
  );

  // Desktop always connects in the background when enabled or to receive Wireless Remote Control commands.
  const wsDevice = isDesktop ? 'desktop' : isMobile ? 'mobile' : 'web';
  const { connected, peerCount, sendMessage } = useSyncSocket({
    room: activeRoom,
    device: wsDevice,
    enabled: syncEnabled || isDesktop,
    onMessage: handleIncomingSync,
  });
  syncSocketRef.current = sendMessage;

  // Apply subtitle mode cleanly to HTML5 textTracks.
  useEffect(() => {
    const v = videoRef.current;
    if (!v) return;
    const tracks = v.textTracks;
    for (let i = 0; i < tracks.length; i++) {
      tracks[i].mode = i === activeSubIndex ? 'showing' : 'disabled';
    }
  }, [activeSubIndex, streamSrc]);

  // Resume initial non-remux position once metadata loads.
  const handleLoadedMetadata = () => {
    const v = videoRef.current;
    if (!v) return;
    if (!isRemux && Number.isFinite(v.duration) && v.duration > 0) {
      setDuration(v.duration);
    }
    if (!isRemux && resumeBase > 1 && v.currentTime < 1) {
      v.currentTime = resumeBase;
      setCurrentTime(resumeBase);
    }
    v.playbackRate = playbackRate;
    v.volume = volume;
    v.muted = muted;
  };

  // Auto-save playback progress every 5 seconds while playing.
  useEffect(() => {
    if (!playing || !media || localFile) return;
    const id = window.setInterval(() => {
      void saveCurrentProgress();
    }, 5000);
    return () => window.clearInterval(id);
  }, [playing, media, localFile, saveCurrentProgress]);

  const scheduleHideControls = useCallback(() => {
    if (hideTimerRef.current) window.clearTimeout(hideTimerRef.current);
    hideTimerRef.current = window.setTimeout(() => {
      if (videoRef.current && !videoRef.current.paused) {
        setControlsVisible(false);
      }
    }, 3000);
  }, []);

  const revealControls = useCallback(() => {
    setControlsVisible(true);
    scheduleHideControls();
  }, [scheduleHideControls]);

  useEffect(() => {
    return () => {
      if (hideTimerRef.current) window.clearTimeout(hideTimerRef.current);
      if (toastTimerRef.current) window.clearTimeout(toastTimerRef.current);
    };
  }, []);

  useEffect(() => {
    if (isDesktop) {
      void isDesktopFullscreen?.()
        ?.then((fs) => {
          if (typeof fs === 'boolean') setIsFullscreen(fs);
        })
        .catch(() => {});
      return;
    }
    const onFullscreenChange = () => {
      setIsFullscreen(Boolean(document.fullscreenElement));
    };
    document.addEventListener('fullscreenchange', onFullscreenChange);
    return () => document.removeEventListener('fullscreenchange', onFullscreenChange);
  }, [isDesktop, isDesktopFullscreen]);

  const togglePlay = useCallback(() => {
    const v = videoRef.current;
    if (!v) return;
    if (v.paused) {
      void v.play().catch(() => {});
    } else {
      v.pause();
    }
    revealControls();
  }, [revealControls]);

  const toggleFullscreen = useCallback(async () => {
    if (isDesktop) {
      try {
        const next = await toggleDesktopFullscreen();
        if (typeof next === 'boolean') {
          setIsFullscreen(next);
        } else {
          setIsFullscreen((prev) => !prev);
        }
      } catch {
        setIsFullscreen((prev) => !prev);
      }
      return;
    }
    const el = containerRef.current;
    if (!el) return;
    try {
      if (!document.fullscreenElement) {
        await el.requestFullscreen();
        setIsFullscreen(true);
      } else {
        await document.exitFullscreen();
        setIsFullscreen(false);
      }
    } catch {
      setIsFullscreen((prev) => !prev);
    }
  }, [isDesktop, toggleDesktopFullscreen]);

  const handleExit = useCallback(async () => {
    await saveCurrentProgress();
    if (isDesktop) {
      await setDesktopFullscreen(false)?.catch?.(() => {});
    } else if (document.fullscreenElement) {
      await document.exitFullscreen().catch(() => {});
    }
    onExit();
  }, [isDesktop, onExit, saveCurrentProgress, setDesktopFullscreen]);

  // In-player keyboard shortcuts (PRD 4.2).
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (
        e.target instanceof HTMLInputElement ||
        e.target instanceof HTMLTextAreaElement ||
        e.target instanceof HTMLSelectElement
      ) {
        return;
      }
      const v = videoRef.current;
      switch (e.key) {
        case ' ':
          e.preventDefault();
          if (e.target instanceof HTMLButtonElement) e.target.blur();
          togglePlay();
          break;
        case 'ArrowLeft':
          e.preventDefault();
          seekTo(effectiveTimeRef.current - 10, true);
          showToast('-10s');
          revealControls();
          break;
        case 'ArrowRight':
          e.preventDefault();
          seekTo(effectiveTimeRef.current + 10, true);
          showToast('+10s');
          revealControls();
          break;
        case 'ArrowUp':
          e.preventDefault();
          if (v) {
            const next = Math.min(1, +(volumeRef.current + 0.05).toFixed(2));
            v.volume = next;
            v.muted = false;
            setVolume(next);
            setMuted(false);
            showToast(`Volume ${Math.round(next * 100)}%`);
          }
          break;
        case 'ArrowDown':
          e.preventDefault();
          if (v) {
            const next = Math.max(0, +(volumeRef.current - 0.05).toFixed(2));
            v.volume = next;
            setVolume(next);
            showToast(`Volume ${Math.round(next * 100)}%`);
          }
          break;
        case 'f':
        case 'F':
          e.preventDefault();
          void toggleFullscreen();
          break;
        case 'm':
        case 'M':
          e.preventDefault();
          if (v) {
            v.muted = !v.muted;
            setMuted(v.muted);
            showToast(v.muted ? 'Muted' : 'Unmuted');
          }
          break;
        case 'c':
        case 'C':
          e.preventDefault();
          cycleSubtitles();
          break;
        case 'Escape':
          e.preventDefault();
          void handleExit();
          break;
      }
    };

    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [
    cycleSubtitles,
    handleExit,
    revealControls,
    seekTo,
    showToast,
    toggleFullscreen,
    togglePlay,
  ]);

  const title = localFile ? localFile.name : media?.title || 'Playing';
  const subtitleBadge = localFile ? 'LOCAL FILE' : media ? formatEpisodeLabel(media) : '';
  const totalDuration = duration || media?.duration_sec || 0;
  const pct = totalDuration > 0 ? Math.min(100, (effectiveTime / totalDuration) * 100) : 0;

  return (
    <div
      ref={containerRef}
      onMouseMove={revealControls}
      onPointerMove={revealControls}
      onPointerDown={revealControls}
      onClick={() => revealControls()}
      className={`fixed inset-0 z-40 isolate overflow-hidden bg-black select-none ${
        !controlsVisible && playing ? 'cursor-none' : ''
      }`}
    >
      <video
        ref={videoRef}
        src={streamSrc}
        autoPlay
        crossOrigin="anonymous"
        className="relative z-0 h-full w-full object-contain"
        onClick={(e) => {
          e.stopPropagation();
          togglePlay();
        }}
        onLoadedMetadata={handleLoadedMetadata}
        onTimeUpdate={() => {
          const v = videoRef.current;
          if (!v) return;
          setCurrentTime(v.currentTime);
        }}
        onPlay={() => {
          setPlaying(true);
          scheduleHideControls();
          if (!suppressBroadcastRef.current && syncEnabled && media) {
            sendMessage({
              type: 'PLAY',
              media_id: media.id,
              title: media.title,
              position: effectiveTime,
              duration: totalDuration,
              is_playing: true,
            });
          }
        }}
        onPause={() => {
          setPlaying(false);
          setControlsVisible(true);
          if (hideTimerRef.current) window.clearTimeout(hideTimerRef.current);
          void saveCurrentProgress();
          if (!suppressBroadcastRef.current && syncEnabled && media) {
            sendMessage({
              type: 'PAUSE',
              media_id: media.id,
              title: media.title,
              position: effectiveTime,
              duration: totalDuration,
              is_playing: false,
            });
          }
        }}
        onEnded={() => {
          void saveCurrentProgress(totalDuration, totalDuration);
          if (detail?.next_item) {
            onSelectMedia(detail.next_item);
          }
        }}
      >
        {(detail?.subtitles ?? []).map((sub, idx) => (
          <track
            key={sub.id}
            kind="subtitles"
            label={sub.label}
            srcLang={sub.language}
            src={resolveAssetUrl(sub.url)}
            default={idx === 0}
          />
        ))}
        {localFile?.subtitleUrl && (
          <track kind="subtitles" label="Local Subtitle" src={localFile.subtitleUrl} default />
        )}
      </video>

      {toast && (
        <div className="pointer-events-none absolute top-20 left-1/2 z-30 -translate-x-1/2 rounded border border-[#2A2A27] bg-[#1A1A18] px-3.5 py-1.5 text-xs font-medium text-[#F5F5F3] shadow-card">
          {toast}
        </div>
      )}

      {/* Top Overlay Bar */}
      <div
        className={`absolute inset-x-0 top-0 z-20 will-change-[opacity] flex items-center justify-between gap-4 bg-gradient-to-b from-black/90 via-black/50 to-transparent px-5 py-4 transition-opacity duration-200 ${
          controlsVisible ? 'opacity-100' : 'opacity-0 pointer-events-none'
        }`}
      >
        <div className="flex items-center gap-3 min-w-0">
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation();
              void handleExit();
            }}
            className="flex h-9 w-9 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:bg-[#242421]"
          >
            <ArrowLeft className="h-4 w-4" />
          </button>
          <div className="min-w-0">
            <h1 className="text-sm sm:text-base font-semibold text-[#F5F5F3] truncate">{title}</h1>
            <p className="text-xs font-mono text-[#9E9E98]">
              {subtitleBadge}
              {isRemux ? ' · FFmpeg Live Remux' : ''}
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {!localFile && (
            <button
              type="button"
              onClick={(e) => {
                e.stopPropagation();
                setSyncOpen((prev) => !prev);
              }}
              className={`flex items-center gap-2 rounded border px-3 py-1.5 text-xs font-medium transition-colors ${
                syncEnabled && connected
                  ? 'border-[#C5A46D] bg-[#1A1A18] text-[#C5A46D]'
                  : 'border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:bg-[#242421]'
              }`}
            >
              <Users className="h-3.5 w-3.5" />
              <span>{syncEnabled ? `${activeRoom} (${peerCount})` : 'Watch-Party'}</span>
            </button>
          )}
        </div>
      </div>

      {/* Watch-Party Room Popover */}
      {syncOpen && (
        <div
          onClick={(e) => e.stopPropagation()}
          className="absolute top-16 right-5 z-50 w-72 rounded-md border border-[#2A2A27] bg-[#1A1A18] p-4 shadow-modal space-y-3"
        >
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-[#F5F5F3]">Watch-Party / Sync Room</h3>
            <span className={`text-[11px] font-mono ${connected ? 'text-[#C5A46D]' : 'text-[#9E9E98]'}`}>
              {connected ? `Connected (${peerCount})` : 'Standby'}
            </span>
          </div>
          <p className="text-xs text-[#9E9E98]">
            Share this room code with another CineVault device on your LAN to synchronize play, pause, and seek.
          </p>
          <div className="flex gap-2">
            <input
              type="text"
              value={roomInput}
              onChange={(e) => setRoomInput(e.target.value.toUpperCase())}
              className="w-full rounded border border-[#2A2A27] bg-[#111110] px-2.5 py-1.5 text-xs font-mono uppercase text-[#F5F5F3]"
              placeholder="ROOM-101"
            />
            <button
              type="button"
              onClick={() => {
                const clean = roomInput.trim().toUpperCase() || 'ROOM-101';
                setActiveRoom(clean);
                setSyncEnabled(true);
                localStorage.setItem('cinevault_room', clean);
                localStorage.setItem('cinevault_sync_enabled', '1');
                showToast(`Joined ${clean}`);
              }}
              className="rounded bg-[#C5A46D] px-3 py-1.5 text-xs font-semibold text-[#111110]"
            >
              Join
            </button>
          </div>
          {syncEnabled && (
            <button
              type="button"
              onClick={() => {
                setSyncEnabled(false);
                localStorage.removeItem('cinevault_sync_enabled');
                setSyncOpen(false);
              }}
              className="w-full rounded border border-[#2A2A27] bg-[#111110] py-1.5 text-xs text-[#9E9E98] hover:text-[#F5F5F3]"
            >
              Leave Watch-Party
            </button>
          )}
        </div>
      )}

      {/* Bottom Controls Overlay */}
      <div
        onClick={(e) => e.stopPropagation()}
        className={`absolute inset-x-0 bottom-0 z-20 will-change-[opacity] bg-gradient-to-t from-black/95 via-black/75 to-transparent px-5 pb-5 pt-10 transition-opacity duration-200 ${
          controlsVisible ? 'opacity-100' : 'opacity-0 pointer-events-none'
        }`}
      >
        {/* Seek Scrub Bar */}
        <div className="mb-3 flex items-center gap-3">
          <span className="w-14 text-right text-xs font-mono text-[#F5F5F3]">
            {formatTime(effectiveTime)}
          </span>
          <input
            type="range"
            min={0}
            max={Math.max(1, totalDuration)}
            step={0.5}
            value={Math.min(effectiveTime, Math.max(1, totalDuration))}
            onChange={(e) => seekTo(Number(e.target.value), true)}
            aria-label="Seek timeline"
            className="h-1.5 w-full cursor-pointer accent-[#C5A46D] bg-[#2A2A27] rounded-lg"
            style={{
              background: `linear-gradient(to right, #C5A46D ${pct}%, #2A2A27 ${pct}%)`,
            }}
          />
          <span className="w-14 text-xs font-mono text-[#9E9E98]">{formatTime(totalDuration)}</span>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={togglePlay}
              aria-label={playing ? 'Pause' : 'Play'}
              className="flex h-10 w-10 items-center justify-center rounded-md bg-[#C5A46D] text-[#111110] hover:bg-[#d3b47f]"
            >
              {playing ? <Pause className="h-5 w-5 fill-current" /> : <Play className="h-5 w-5 fill-current ml-0.5" />}
            </button>

            <button
              type="button"
              onClick={() => seekTo(effectiveTime - 10, true)}
              title="Rewind 10s (Left Arrow)"
              className="flex h-9 w-9 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:bg-[#242421]"
            >
              <RotateCcw className="h-4 w-4" />
            </button>

            <button
              type="button"
              onClick={() => seekTo(effectiveTime + 10, true)}
              title="Forward 10s (Right Arrow)"
              className="flex h-9 w-9 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:bg-[#242421]"
            >
              <RotateCw className="h-4 w-4" />
            </button>

            <div className="hidden sm:flex items-center gap-2 ml-2">
              <button
                type="button"
                onClick={() => {
                  const v = videoRef.current;
                  if (!v) return;
                  v.muted = !v.muted;
                  setMuted(v.muted);
                }}
                className="flex h-9 w-9 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:bg-[#242421]"
              >
                {muted || volume === 0 ? <VolumeX className="h-4 w-4" /> : <Volume2 className="h-4 w-4" />}
              </button>
              <input
                type="range"
                min={0}
                max={1}
                step={0.05}
                value={muted ? 0 : volume}
                onChange={(e) => {
                  const next = Number(e.target.value);
                  const v = videoRef.current;
                  if (v) {
                    v.volume = next;
                    v.muted = next === 0;
                  }
                  setVolume(next);
                  setMuted(next === 0);
                }}
                aria-label="Volume"
                className="w-20 accent-[#C5A46D]"
              />
            </div>
          </div>

          <div className="flex items-center gap-2">
            {detail?.next_item && (
              <button
                type="button"
                onClick={() => {
                  void saveCurrentProgress();
                  onSelectMedia(detail.next_item!);
                }}
                className="flex items-center gap-1.5 rounded border border-[#2A2A27] bg-[#1A1A18] px-3 py-1.5 text-xs font-medium text-[#F5F5F3] hover:bg-[#242421]"
              >
                <SkipForward className="h-3.5 w-3.5 text-[#C5A46D]" />
                <span className="hidden md:inline">Next: {detail.next_item.title}</span>
                <span className="md:hidden">Next</span>
              </button>
            )}

            {/* Playback Speed Selector */}
            <div className="relative flex items-center rounded border border-[#2A2A27] bg-[#1A1A18]">
              <select
                value={playbackRate}
                onChange={(e) => {
                  const rate = Number(e.target.value);
                  setPlaybackRate(rate);
                  if (videoRef.current) videoRef.current.playbackRate = rate;
                }}
                aria-label="Playback speed"
                className="bg-transparent px-2.5 py-1.5 text-xs font-mono text-[#F5F5F3] focus:outline-none"
              >
                {SPEEDS.map((s) => (
                  <option key={s} value={s} className="bg-[#1A1A18] text-[#F5F5F3]">
                    {s}x
                  </option>
                ))}
              </select>
            </div>

            {/* Subtitle Track Switcher */}
            {(detail?.subtitles?.length ?? 0) > 0 && (
              <div className="flex items-center gap-1 rounded border border-[#2A2A27] bg-[#1A1A18] px-2 py-1">
                <Captions className="h-3.5 w-3.5 text-[#C5A46D]" />
                <select
                  value={activeSubIndex}
                  onChange={(e) => {
                    const idx = Number(e.target.value);
                    setActiveSubIndex(idx);
                    if (idx >= 0 && detail?.subtitles[idx]) {
                      showToast(`Subtitle: ${detail.subtitles[idx].label}`);
                    } else {
                      showToast('Subtitles: Off');
                    }
                  }}
                  aria-label="Subtitle track"
                  className="bg-transparent text-xs text-[#F5F5F3] focus:outline-none"
                >
                  <option value={-1} className="bg-[#1A1A18]">
                    Subtitles Off
                  </option>
                  {detail?.subtitles.map((sub, idx) => (
                    <option key={sub.id} value={idx} className="bg-[#1A1A18]">
                      {sub.label} {idx === activeSubIndex ? '✓' : ''}
                    </option>
                  ))}
                </select>
                {activeSubIndex >= 0 && <Check className="h-3 w-3 text-[#C5A46D] hidden sm:inline" />}
              </div>
            )}

            <button
              type="button"
              onClick={() => void toggleFullscreen()}
              title="Fullscreen (F)"
              className="flex h-9 w-9 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#F5F5F3] hover:bg-[#242421]"
            >
              {isFullscreen ? <Minimize className="h-4 w-4" /> : <Maximize className="h-4 w-4" />}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
