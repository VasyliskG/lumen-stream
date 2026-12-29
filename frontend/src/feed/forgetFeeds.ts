import type { QueryClient } from '@tanstack/react-query';
import { feedQuery, interestsKey, shortsShelfQuery, similarVideosKey } from '../api/queries.ts';

/** After a change of the interests the saved recommendations are wrong. An open feed stays. */
export function forgetFeeds(queryClient: QueryClient) {
  queryClient.removeQueries({ queryKey: feedQuery.queryKey, type: 'inactive' });
  queryClient.removeQueries({ queryKey: similarVideosKey, type: 'inactive' });
  void queryClient.invalidateQueries({ queryKey: shortsShelfQuery.queryKey });
  void queryClient.invalidateQueries({ queryKey: interestsKey });
}
