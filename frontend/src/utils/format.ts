import type { MediaItem } from '../types/media';

export function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '0:00';
  const total = Math.floor(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) {
    return `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
  }
  return `${m}:${String(s).padStart(2, '0')}`;
}

export function formatRemainingMinutes(item: MediaItem): string {
  const dur = item.progress?.duration_sec || item.duration_sec || 0;
  const pos = item.progress?.position_sec || 0;
  if (dur <= 0) return '';
  const remMin = Math.max(1, Math.ceil((dur - pos) / 60));
  return `${remMin}m left`;
}

export function getProgressPercent(item: MediaItem): number {
  const dur = item.progress?.duration_sec || item.duration_sec || 0;
  const pos = item.progress?.position_sec || 0;
  if (dur <= 0 || pos <= 0) return 0;
  return Math.min(100, Math.max(2, (pos / dur) * 100));
}

export function formatEpisodeLabel(item: MediaItem): string {
  if (item.season_number != null && item.episode_number != null) {
    return `S${String(item.season_number).padStart(2, '0')}E${String(item.episode_number).padStart(2, '0')}`;
  }
  if (item.release_year) {
    return String(item.release_year);
  }
  return item.container_format?.toUpperCase() || 'VIDEO';
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(idx === 0 ? 0 : 1)} ${units[idx]}`;
}
