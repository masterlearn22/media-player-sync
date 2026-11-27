export interface Library {
  id: number;
  name: string;
  folder_path: string;
  media_type: 'movies' | 'series' | 'mixed';
  last_scanned_at?: string;
  item_count: number;
}

export interface Collection {
  id: number;
  name: string;
  sort_mode: 'chronological' | 'release' | 'alphabetical';
  poster_path?: string;
  item_count: number;
}

export interface Subtitle {
  id: number;
  media_id: number;
  language: string;
  label: string;
  file_path: string;
  format: 'srt' | 'vtt' | 'ass';
  url?: string;
}

export interface WatchProgress {
  media_id: number;
  position_sec: number;
  duration_sec: number;
  is_completed: boolean;
  updated_at: string;
}

export interface MediaItem {
  id: number;
  library_id: number;
  collection_id?: number;
  collection_name?: string;
  title: string;
  release_year?: number;
  chronological_order: number;
  season_number?: number;
  episode_number?: number;
  file_path: string;
  file_size_bytes: number;
  container_format: string;
  video_codec?: string;
  audio_codec?: string;
  duration_sec: number;
  poster_url?: string;
  backdrop_url?: string;
  overview?: string;
  is_available: boolean;
  added_at: string;
  progress?: WatchProgress;
}

export interface HomePayload {
  continue_watching: MediaItem[];
  collections: Collection[];
  recently_added: MediaItem[];
}

export interface CollectionDetail {
  collection: Collection;
  items: MediaItem[];
}

export interface MediaDetail {
  media: MediaItem;
  stream_url: string;
  needs_remux: boolean;
  subtitles: Subtitle[];
  next_item?: MediaItem;
  related?: MediaItem[];
}

export interface SearchResult {
  media: MediaItem[];
  collections: Collection[];
}

export interface HealthInfo {
  status: string;
  host: string;
  port: number;
  lan_ips: string[];
  urls: string[];
  ffmpeg_available: boolean;
  ffprobe_available: boolean;
}

export interface ScanSummary {
  library_id: number;
  scanned: number;
  subtitles: number;
  unavailable: boolean;
}

export type SyncMessageType =
  | 'JOIN'
  | 'PLAY'
  | 'PAUSE'
  | 'SEEK'
  | 'CHANGE_MEDIA'
  | 'SYNC_STATE'
  | 'REMOTE_COMMAND'
  | 'ROOM_INFO'
  | 'PING'
  | 'PONG';

export type RemoteCommandName =
  | 'PLAY_PAUSE'
  | 'PLAY'
  | 'PAUSE'
  | 'SEEK_REL'
  | 'SEEK_ABS'
  | 'VOLUME'
  | 'MUTE'
  | 'CYCLE_SUBTITLE'
  | 'FULLSCREEN'
  | 'STATUS_REQUEST';

export interface SyncMessage {
  type: SyncMessageType;
  room: string;
  sender_id: string;
  device: string;
  media_id?: number;
  title?: string;
  position?: number;
  duration?: number;
  is_playing?: boolean;
  command?: RemoteCommandName | string;
  value?: number;
  timestamp: number;
}

export interface RoomSummary {
  room: string;
  client_count: number;
  has_desktop: boolean;
  media_id?: number;
  title?: string;
  is_playing: boolean;
}

export interface LocalMediaFile {
  name: string;
  objectUrl: string;
  sizeBytes: number;
  subtitleUrl?: string;
}

export type AppRoute =
  | { page: 'home' }
  | { page: 'library' }
  | { page: 'collection'; id: number }
  | { page: 'player'; mediaId: number; startAt?: number; localFile?: LocalMediaFile }
  | { page: 'settings' }
  | { page: 'connect' };
