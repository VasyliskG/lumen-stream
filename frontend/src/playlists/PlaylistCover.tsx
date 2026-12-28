import { useQuery } from '@tanstack/react-query';
import { useRef } from 'react';
import type { Playlist } from '../api/client.ts';
import { playlistQuery } from '../api/queries.ts';
import { Icon } from '../ui/Icon.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { useSeen } from '../ui/useSeen.ts';

const noVideo = { thumbnailUrl: null, durationMs: null };

/**
 * The picture of the first video. The list of playlists has no pictures, so every
 * playlist is asked for its videos, but only when its card comes into view.
 */
export function PlaylistCover({ playlist }: { playlist: Playlist }) {
  const box = useRef<HTMLDivElement>(null);
  const isSeen = useSeen(box);
  const { data } = useQuery({
    ...playlistQuery(playlist.id),
    enabled: isSeen && playlist.itemCount > 0,
    staleTime: 10 * 60_000,
    // The page asks about the check of the names by itself.
    refetchInterval: false,
  });
  const first = data?.videos[0];
  return (
    <div ref={box} className="cover">
      <Thumbnail video={first ? { ...first, durationMs: null } : noVideo} />
      <span className="cover-count" aria-hidden="true">
        <Icon name="playlists" />
        {playlist.itemCount}
      </span>
    </div>
  );
}
