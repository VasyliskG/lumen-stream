import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useEffectEvent, useState } from 'react';
import { api, unwrap, type VideoCard } from '../api/client.ts';
import { feedQuery } from '../api/queries.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { showToast } from '../ui/showToast.ts';
import { forgetFeeds } from './forgetFeeds.ts';

export type MarkKind = 'video' | 'channel';
/** What the viewer has hidden on this page, and the video where it was done. */
export type Mark = { kind: MarkKind; video: VideoCard };

function send({ kind, video }: Mark, isHidden: boolean) {
  if (kind === 'video') {
    const params = { path: { videoId: video.id } };
    return isHidden
      ? unwrap(api.PUT('/me/hidden-videos/{videoId}', { params }))
      : unwrap(api.DELETE('/me/hidden-videos/{videoId}', { params }));
  }
  const params = { path: { channelId: video.channel.id } };
  return isHidden
    ? unwrap(api.PUT('/me/hidden-channels/{channelId}', { params }))
    : unwrap(api.DELETE('/me/hidden-channels/{channelId}', { params }));
}

/**
 * Hides videos of an open feed. The feed itself does not load again, so the other videos
 * stay in their places, and the hidden one can come back to its own.
 */
export function useFeedMarks() {
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const [marks, setMarks] = useState<Mark[]>([]);
  const [restored, setRestored] = useState<string>();

  const add = (mark: Mark) => setMarks((all) => [...all, mark]);
  const remove = (mark: Mark) => setMarks((all) => all.filter((one) => one !== mark));

  const change = useMutation({
    // One after another, so a quick "Undo" does not reach the server before the mark.
    scope: { id: 'feed-marks' },
    mutationFn: ({ mark, isHidden }: { mark: Mark; isHidden: boolean }) => send(mark, isHidden),
    onSuccess: () => forgetFeeds(queryClient),
    onError: (error, { mark, isHidden }) => {
      if (isHidden) remove(mark);
      else add(mark);
      if (!recover401(error)) showToast(errorMessage(error));
    },
  });

  // The next visit shows the saved feed until the new one comes, and the hidden videos
  // are still in it.
  const leave = useEffectEvent(() => {
    if (marks.length > 0) queryClient.removeQueries({ queryKey: feedQuery.queryKey });
  });
  useEffect(() => () => leave(), []);

  return {
    marks,
    /** The video that has just come back and gets the focus. */
    restored,
    hide(kind: MarkKind, video: VideoCard) {
      const mark = { kind, video };
      add(mark);
      change.mutate({ mark, isHidden: true });
    },
    undo(mark: Mark) {
      remove(mark);
      setRestored(mark.video.id);
      change.mutate({ mark, isHidden: false });
    },
  };
}
