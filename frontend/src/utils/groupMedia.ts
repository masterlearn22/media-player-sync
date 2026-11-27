import type { MediaItem } from '../types/media';

export interface SeriesGroup {
  kind: 'series';
  key: string;
  title: string;
  releaseYear?: number;
  posterUrl?: string;
  overview?: string;
  episodes: MediaItem[];
  resumeItem: MediaItem;
}

export interface MovieEntry {
  kind: 'movie';
  key: string;
  item: MediaItem;
}

export type DisplayMediaEntry = SeriesGroup | MovieEntry;

/**
 * Collapses series episodes (items with season_number != null) into a single card per series title
 * while preserving the exact position of the first episode in the sorted input list.
 */
export function groupMediaItems(items: MediaItem[]): DisplayMediaEntry[] {
  const titleCounts = new Map<string, number>();
  for (const item of items) {
    const key = `${item.collection_id ?? 'lib'}:${item.title.trim().toLowerCase()}`;
    titleCounts.set(key, (titleCounts.get(key) ?? 0) + 1);
  }

  const entries: DisplayMediaEntry[] = [];
  const seriesMap = new Map<string, SeriesGroup>();

  for (const item of items) {
    const normTitle = item.title.trim().toLowerCase();
    const mapKey = `${item.collection_id ?? 'lib'}:${normTitle}`;
    const isMultiPart = item.season_number != null || (titleCounts.get(mapKey) ?? 0) >= 2;

    if (!isMultiPart) {
      entries.push({
        kind: 'movie',
        key: `movie-${item.id}`,
        item,
      });
      continue;
    }

    let group = seriesMap.get(mapKey);

    if (!group) {
      group = {
        kind: 'series',
        key: `series-${mapKey}`,
        title: item.title,
        releaseYear: item.release_year,
        posterUrl: item.poster_url,
        overview: item.overview,
        episodes: [],
        resumeItem: item,
      };
      seriesMap.set(mapKey, group);
      entries.push(group);
    }

    group.episodes.push(item);
    if (!group.posterUrl && item.poster_url) {
      group.posterUrl = item.poster_url;
    }
    if (!group.overview && item.overview) {
      group.overview = item.overview;
    }
    if (!group.releaseYear && item.release_year) {
      group.releaseYear = item.release_year;
    }
  }

  for (const group of seriesMap.values()) {
    group.episodes.sort((a, b) => {
      const sa = a.season_number ?? 0;
      const sb = b.season_number ?? 0;
      if (sa !== sb) return sa - sb;
      const ea = a.episode_number ?? 0;
      const eb = b.episode_number ?? 0;
      if (ea !== eb) return ea - eb;
      return a.id - b.id;
    });

    // Prefer the most recently watched incomplete episode, else first unwatched episode, else episode 1.
    const inProgress = group.episodes
      .filter((ep) => ep.progress && !ep.progress.is_completed && ep.progress.position_sec > 0)
      .sort((a, b) => {
        const ta = new Date(a.progress?.updated_at || 0).getTime();
        const tb = new Date(b.progress?.updated_at || 0).getTime();
        return tb - ta;
      })[0];

    const firstUnwatched = group.episodes.find((ep) => !ep.progress?.is_completed);
    group.resumeItem = inProgress ?? firstUnwatched ?? group.episodes[0];
  }

  return entries;
}
