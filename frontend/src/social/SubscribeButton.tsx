import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type Channel } from '../api/client.ts';
import { channelQuery, subscriptionsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { changeShorts } from '../shorts/shortCache.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { useSignInRedirect } from './signIn.ts';

type Props = {
  channelId: string;
  /** Known from the feed of short videos, so the channel is not asked for. */
  isSubscribed?: boolean;
};

export function SubscribeButton({ channelId, isSubscribed }: Props) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const isOwn = Boolean(user && user.channelId === channelId);
  const key = channelQuery(channelId).queryKey;
  const { data: channel } = useQuery({
    ...channelQuery(channelId),
    enabled: Boolean(user) && !isOwn && isSubscribed === undefined,
  });

  const current = isSubscribed ?? channel?.isSubscribed;

  function showInShorts(next: boolean) {
    changeShorts(queryClient, (item) =>
      item.video.channel.id === channelId ? { ...item, isSubscribed: next } : item,
    );
  }

  const toggle = useMutation({
    mutationFn: (nextSubscribed: boolean) => {
      const params = { path: { channelId } };
      return unwrap(
        nextSubscribed
          ? api.PUT('/channels/{channelId}/subscription', { params })
          : api.DELETE('/channels/{channelId}/subscription', { params }),
      );
    },
    onMutate: async (nextSubscribed) => {
      await queryClient.cancelQueries({ queryKey: key, exact: true });
      const previous = queryClient.getQueryData<Channel>(key);
      if (previous) {
        queryClient.setQueryData<Channel>(key, {
          ...previous,
          isSubscribed: nextSubscribed,
          subscriberCount: Math.max(0, previous.subscriberCount + (nextSubscribed ? 1 : -1)),
        });
      }
      showInShorts(nextSubscribed);
      return { previous };
    },
    onError: (error, nextSubscribed, context) => {
      showInShorts(!nextSubscribed);
      if (context?.previous) queryClient.setQueryData(key, context.previous);
      recover401(error);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: subscriptionsQuery.queryKey });
    },
  });

  if (isOwn) return null;

  const subscribed = Boolean(user && current);
  const failed =
    toggle.error && !(toggle.error instanceof ApiError && toggle.error.status === 401)
      ? toggle.error
      : null;

  return (
    <div className="toggle-box">
      <button
        type="button"
        className="toggle"
        aria-pressed={subscribed}
        disabled={Boolean(user) && current === undefined}
        onClick={() => {
          if (!user) return goToSignIn();
          if (current !== undefined && !toggle.isPending) toggle.mutate(!current);
        }}
      >
        {subscribed ? t.social.subscribed : t.social.subscribe}
      </button>
      <div role="alert">{failed && <p className="form-error">{errorMessage(failed)(t)}</p>}</div>
    </div>
  );
}
