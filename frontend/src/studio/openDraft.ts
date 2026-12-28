import type { QueryClient } from '@tanstack/react-query';
import { redirect, type LoaderFunctionArgs } from 'react-router';
import type { StudioVideo } from '../api/client.ts';
import { studioVideoQuery } from '../api/queries.ts';
import { requireChannel } from '../auth/guards.ts';

/** Route loader: the video from the address if it still waits for a file. Null means
 * that the form is for a new one. */
export function openDraft(queryClient: QueryClient) {
  const allowed = requireChannel(queryClient);
  return async (args: LoaderFunctionArgs): Promise<StudioVideo | null> => {
    await allowed(args);
    const id = new URL(args.request.url).searchParams.get('draft');
    if (!id) return null;
    const video = await queryClient.fetchQuery({ ...studioVideoQuery(id), staleTime: 0 });
    if (video.status !== 'awaiting_upload') throw redirect(`/studio/videos/${id}`);
    return video;
  };
}
