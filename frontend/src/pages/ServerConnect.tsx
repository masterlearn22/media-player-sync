import {
  Captions,
  CheckCircle2,
  Film,
  FolderOpen,
  Gamepad2,
  Maximize,
  Pause,
  Play,
  RotateCcw,
  RotateCw,
  Server,
  Smartphone,
  Volume2,
  VolumeX,
  WifiOff,
} from 'lucide-react';
import { useState } from 'react';
import { usePlatform } from '../hooks/usePlatform';
import { useSyncSocket } from '../hooks/useSyncSocket';
import {
  api,
  getSavedServers,
  getStoredServerUrl,
  setStoredServerUrl,
} from '../services/api';
import type { AppRoute, HealthInfo, LocalMediaFile, RemoteCommandName, SyncMessage } from '../types/media';
import { formatTime } from '../utils/format';

interface ServerConnectProps {
  onNavigate: (route: AppRoute) => void;
  onServerChanged: () => void;
}

type ConnectTab = 'stream' | 'remote' | 'offline';

function convertSrtTextToBlobUrl(raw: string): string {
  const clean = raw.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n');
  const converted = clean.replace(/(\d{1,2}:\d{2}:\d{2}),(\d{3})/g, '$1.$2');
  const vtt = converted.trimStart().startsWith('WEBVTT')
    ? converted
    : `WEBVTT\n\n${converted.trimStart()}`;
  return URL.createObjectURL(new Blob([vtt], { type: 'text/vtt' }));
}

export function ServerConnect({ onNavigate, onServerChanged }: ServerConnectProps) {
  const { isMobile } = usePlatform();
  const [tab, setTab] = useState<ConnectTab>('stream');
  const [serverInput, setServerInput] = useState(() => getStoredServerUrl() || '192.168.1.10:8096');
  const [savedServers, setSavedServers] = useState<string[]>(() => getSavedServers());
  const [testing, setTesting] = useState(false);
  const [health, setHealth] = useState<HealthInfo | null>(null);
  const [connectError, setConnectError] = useState('');

  // Remote Control state
  const [roomCode, setRoomCode] = useState(() => localStorage.getItem('cinevault_room') || 'ROOM-101');
  const [remoteStatus, setRemoteStatus] = useState<{
    title?: string;
    position: number;
    duration: number;
    isPlaying: boolean;
  }>({ position: 0, duration: 0, isPlaying: false });
  const [remoteVolume, setRemoteVolume] = useState(1);

  // Offline local video state
  const [pickedVideo, setPickedVideo] = useState<LocalMediaFile | null>(null);

  const { connected: wsConnected, peerCount, sendMessage } = useSyncSocket({
    room: roomCode,
    device: isMobile ? 'mobile' : 'web',
    enabled: tab === 'remote' && Boolean(getStoredServerUrl()),
    onMessage: (msg: SyncMessage) => {
      if (msg.type === 'SYNC_STATE' || msg.type === 'PLAY' || msg.type === 'PAUSE' || msg.type === 'SEEK') {
        setRemoteStatus({
          title: msg.title || remoteStatus.title,
          position: msg.position ?? remoteStatus.position,
          duration: msg.duration ?? remoteStatus.duration,
          isPlaying: msg.type === 'PLAY' ? true : msg.type === 'PAUSE' ? false : Boolean(msg.is_playing),
        });
      }
    },
  });

  const handleTestAndConnect = async (rawTarget?: string) => {
    const candidate = rawTarget ?? serverInput;
    setTesting(true);
    setConnectError('');
    try {
      const info = await api.testConnection(candidate);
      const saved = setStoredServerUrl(candidate);
      setServerInput(saved);
      setSavedServers(getSavedServers());
      setHealth(info);
      onServerChanged();
    } catch (err) {
      setHealth(null);
      setConnectError(err instanceof Error ? err.message : 'Cannot reach desktop server');
    } finally {
      setTesting(false);
    }
  };

  const sendRemote = (command: RemoteCommandName, value?: number) => {
    sendMessage({
      type: 'REMOTE_COMMAND',
      command,
      value,
    });
  };

  const handlePickVideoFile = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    if (pickedVideo?.objectUrl) {
      URL.revokeObjectURL(pickedVideo.objectUrl);
    }
    const url = URL.createObjectURL(file);
    setPickedVideo({
      name: file.name,
      objectUrl: url,
      sizeBytes: file.size,
      subtitleUrl: pickedVideo?.subtitleUrl,
    });
  };

  const handlePickSubtitleFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file || !pickedVideo) return;
    const text = await file.text();
    const subUrl = convertSrtTextToBlobUrl(text);
    setPickedVideo({ ...pickedVideo, subtitleUrl: subUrl });
  };

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-[#F5F5F3]">Connect & Mobile Control</h1>
        <p className="text-xs text-[#9E9E98] mt-1">
          Stream from your laptop SSD over Wi-Fi/Tailscale, control the desktop player remotely, or play offline device videos.
        </p>
      </div>

      {/* Mode Switch Tabs */}
      <div className="grid grid-cols-3 rounded-md border border-[#2A2A27] bg-[#1A1A18] p-1 gap-1">
        <button
          type="button"
          data-nav-item="true"
          onClick={() => setTab('stream')}
          className={`flex items-center justify-center gap-2 rounded py-2 text-xs font-medium transition-colors ${
            tab === 'stream' ? 'bg-[#C5A46D] text-[#111110]' : 'text-[#9E9E98] hover:text-[#F5F5F3]'
          }`}
        >
          <Smartphone className="h-3.5 w-3.5" />
          <span>Stream on Phone</span>
        </button>
        <button
          type="button"
          data-nav-item="true"
          onClick={() => setTab('remote')}
          className={`flex items-center justify-center gap-2 rounded py-2 text-xs font-medium transition-colors ${
            tab === 'remote' ? 'bg-[#C5A46D] text-[#111110]' : 'text-[#9E9E98] hover:text-[#F5F5F3]'
          }`}
        >
          <Gamepad2 className="h-3.5 w-3.5" />
          <span>Desktop Remote</span>
        </button>
        <button
          type="button"
          data-nav-item="true"
          onClick={() => setTab('offline')}
          className={`flex items-center justify-center gap-2 rounded py-2 text-xs font-medium transition-colors ${
            tab === 'offline' ? 'bg-[#C5A46D] text-[#111110]' : 'text-[#9E9E98] hover:text-[#F5F5F3]'
          }`}
        >
          <WifiOff className="h-3.5 w-3.5" />
          <span>Offline Local</span>
        </button>
      </div>

      {tab === 'stream' && (
        <section className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-5 space-y-4">
          <div className="flex items-center gap-2">
            <Server className="h-4 w-4 text-[#C5A46D]" />
            <h2 className="text-sm font-semibold text-[#F5F5F3]">Desktop Server Address</h2>
          </div>

          <div className="flex flex-col sm:flex-row gap-2.5">
            <input
              type="text"
              value={serverInput}
              onChange={(e) => setServerInput(e.target.value)}
              placeholder="192.168.1.10:8096"
              className="w-full rounded border border-[#2A2A27] bg-[#111110] px-3 py-2 text-sm font-mono text-[#F5F5F3] placeholder:text-[#9E9E98]"
            />
            <button
              type="button"
              disabled={testing}
              onClick={() => void handleTestAndConnect()}
              className="shrink-0 rounded bg-[#C5A46D] px-4 py-2 text-xs font-semibold text-[#111110] disabled:opacity-50"
            >
              {testing ? 'Testing...' : 'Test & Connect'}
            </button>
          </div>

          {connectError && (
            <div className="rounded border border-[#4a2b2b] bg-[#1f1515] px-3 py-2 text-xs text-[#e3a3a3]">
              {connectError}
            </div>
          )}

          {health && (
            <div className="rounded border border-[#C5A46D]/60 bg-[#111110] p-3.5 space-y-2.5">
              <div className="flex items-center justify-between text-xs">
                <span className="inline-flex items-center gap-1.5 font-medium text-[#C5A46D]">
                  <CheckCircle2 className="h-4 w-4" />
                  Connected to CineVault Desktop
                </span>
                <span className="font-mono text-[#9E9E98]">
                  {health.ffmpeg_available ? 'FFmpeg Ready' : 'Direct Play'}
                </span>
              </div>
              <button
                type="button"
                onClick={() => onNavigate({ page: 'home' })}
                className="w-full rounded bg-[#C5A46D] py-2 text-xs font-semibold text-[#111110]"
              >
                Open Media Library
              </button>
            </div>
          )}

          {savedServers.length > 0 && (
            <div className="space-y-2 pt-2 border-t border-[#2A2A27]">
              <p className="text-[11px] uppercase tracking-wider text-[#9E9E98]">Recent Servers</p>
              <div className="flex flex-wrap gap-2">
                {savedServers.map((url) => (
                  <button
                    key={url}
                    type="button"
                    onClick={() => {
                      setServerInput(url);
                      void handleTestAndConnect(url);
                    }}
                    className="rounded border border-[#2A2A27] bg-[#111110] px-3 py-1.5 text-xs font-mono text-[#F5F5F3] hover:border-[#C5A46D]"
                  >
                    {url}
                  </button>
                ))}
              </div>
            </div>
          )}
        </section>
      )}

      {tab === 'remote' && (
        <section className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-5 space-y-5">
          <div className="flex items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-[#F5F5F3]">Wireless Desktop Remote</h2>
              <p className="text-xs text-[#9E9E98]">
                {wsConnected ? `Connected to ${roomCode} (${peerCount} devices)` : 'Connect to desktop server first'}
              </p>
            </div>
            <input
              type="text"
              value={roomCode}
              onChange={(e) => {
                const v = e.target.value.toUpperCase();
                setRoomCode(v);
                localStorage.setItem('cinevault_room', v);
              }}
              className="w-28 rounded border border-[#2A2A27] bg-[#111110] px-2.5 py-1.5 text-center text-xs font-mono uppercase text-[#C5A46D]"
            />
          </div>

          <div className="rounded border border-[#2A2A27] bg-[#111110] p-4 flex items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="text-xs uppercase tracking-wider text-[#9E9E98]">Desktop Now Playing</div>
              <div className="text-sm font-medium text-[#F5F5F3] truncate mt-0.5">
                {remoteStatus.title || 'Waiting for active desktop player...'}
              </div>
              {remoteStatus.duration > 0 && (
                <div className="text-xs font-mono text-[#C5A46D] mt-0.5">
                  {formatTime(remoteStatus.position)} / {formatTime(remoteStatus.duration)}
                </div>
              )}
            </div>
            <button
              type="button"
              onClick={() => sendRemote('STATUS_REQUEST')}
              className="rounded border border-[#2A2A27] bg-[#1A1A18] px-3 py-1.5 text-xs text-[#F5F5F3] hover:border-[#C5A46D]"
            >
              Sync Status
            </button>
          </div>

          <div className="grid grid-cols-3 gap-3">
            <button
              type="button"
              onClick={() => sendRemote('SEEK_REL', -10)}
              className="flex flex-col items-center justify-center gap-1.5 rounded-md border border-[#2A2A27] bg-[#111110] py-4 text-xs text-[#F5F5F3] hover:bg-[#242421]"
            >
              <RotateCcw className="h-5 w-5" />
              <span>-10s</span>
            </button>
            <button
              type="button"
              onClick={() => sendRemote('PLAY_PAUSE')}
              className="flex flex-col items-center justify-center gap-1.5 rounded-md bg-[#C5A46D] py-4 text-xs font-semibold text-[#111110]"
            >
              {remoteStatus.isPlaying ? <Pause className="h-6 w-6 fill-current" /> : <Play className="h-6 w-6 fill-current" />}
              <span>{remoteStatus.isPlaying ? 'Pause' : 'Play'}</span>
            </button>
            <button
              type="button"
              onClick={() => sendRemote('SEEK_REL', 10)}
              className="flex flex-col items-center justify-center gap-1.5 rounded-md border border-[#2A2A27] bg-[#111110] py-4 text-xs text-[#F5F5F3] hover:bg-[#242421]"
            >
              <RotateCw className="h-5 w-5" />
              <span>+10s</span>
            </button>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <button
              type="button"
              onClick={() => sendRemote('CYCLE_SUBTITLE')}
              className="flex items-center justify-center gap-2 rounded border border-[#2A2A27] bg-[#111110] py-3 text-xs text-[#F5F5F3] hover:bg-[#242421]"
            >
              <Captions className="h-4 w-4 text-[#C5A46D]" />
              <span>Cycle Subtitles</span>
            </button>
            <button
              type="button"
              onClick={() => sendRemote('FULLSCREEN')}
              className="flex items-center justify-center gap-2 rounded border border-[#2A2A27] bg-[#111110] py-3 text-xs text-[#F5F5F3] hover:bg-[#242421]"
            >
              <Maximize className="h-4 w-4 text-[#C5A46D]" />
              <span>Toggle Fullscreen</span>
            </button>
          </div>

          <div className="flex items-center gap-3 pt-1">
            <button
              type="button"
              onClick={() => sendRemote('MUTE')}
              className="flex h-9 w-9 items-center justify-center rounded border border-[#2A2A27] bg-[#111110] text-[#F5F5F3]"
            >
              {remoteVolume === 0 ? <VolumeX className="h-4 w-4" /> : <Volume2 className="h-4 w-4" />}
            </button>
            <input
              type="range"
              min={0}
              max={1}
              step={0.05}
              value={remoteVolume}
              onChange={(e) => {
                const v = Number(e.target.value);
                setRemoteVolume(v);
                sendRemote('VOLUME', v);
              }}
              className="w-full accent-[#C5A46D]"
            />
            <span className="w-10 text-right text-xs font-mono text-[#9E9E98]">
              {Math.round(remoteVolume * 100)}%
            </span>
          </div>
        </section>
      )}

      {tab === 'offline' && (
        <section className="rounded-md border border-[#2A2A27] bg-[#1A1A18] p-5 space-y-4">
          <div className="flex items-center gap-2">
            <Film className="h-4 w-4 text-[#C5A46D]" />
            <h2 className="text-sm font-semibold text-[#F5F5F3]">Offline Local Storage Playback</h2>
          </div>
          <p className="text-xs text-[#9E9E98]">
            Play any `.mp4`, `.webm`, or `.mkv` video stored directly on your device without connecting to a desktop server.
          </p>

          <div className="flex flex-wrap gap-3">
            <label className="inline-flex cursor-pointer items-center gap-2 rounded border border-[#2A2A27] bg-[#111110] px-4 py-2 text-xs font-medium text-[#F5F5F3] hover:border-[#C5A46D]">
              <FolderOpen className="h-4 w-4 text-[#C5A46D]" />
              <span>Choose Video File</span>
              <input
                type="file"
                accept="video/*,.mkv,.mp4,.webm,.mov,.avi"
                onChange={handlePickVideoFile}
                className="hidden"
              />
            </label>

            {pickedVideo && (
              <label className="inline-flex cursor-pointer items-center gap-2 rounded border border-[#2A2A27] bg-[#111110] px-4 py-2 text-xs font-medium text-[#F5F5F3] hover:border-[#C5A46D]">
                <Captions className="h-4 w-4 text-[#C5A46D]" />
                <span>Add Subtitle (.srt / .vtt)</span>
                <input
                  type="file"
                  accept=".srt,.vtt"
                  onChange={(e) => void handlePickSubtitleFile(e)}
                  className="hidden"
                />
              </label>
            )}
          </div>

          {pickedVideo && (
            <div className="flex items-center justify-between gap-3 rounded border border-[#2A2A27] bg-[#111110] p-3">
              <div className="min-w-0">
                <div className="text-sm font-medium text-[#F5F5F3] truncate">{pickedVideo.name}</div>
                <div className="text-xs text-[#9E9E98]">
                  {(pickedVideo.sizeBytes / (1024 * 1024)).toFixed(1)} MB
                  {pickedVideo.subtitleUrl ? ' · Subtitle loaded' : ''}
                </div>
              </div>
              <button
                type="button"
                onClick={() =>
                  onNavigate({
                    page: 'player',
                    mediaId: 0,
                    localFile: pickedVideo,
                  })
                }
                className="inline-flex items-center gap-1.5 rounded bg-[#C5A46D] px-4 py-2 text-xs font-semibold text-[#111110]"
              >
                <Play className="h-3.5 w-3.5 fill-current" />
                Play Now
              </button>
            </div>
          )}
        </section>
      )}
    </div>
  );
}
