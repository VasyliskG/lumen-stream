import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
  type InfiniteData,
  type UseInfiniteQueryResult,
} from '@tanstack/react-query';
import { useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { api, unwrap, type Category } from '../api/client.ts';
import {
  categoriesQuery,
  hiddenChannelsQuery,
  hiddenVideosQuery,
  topicsQuery,
} from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { cardUrl } from '../shorts/shortUrl.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { focusTitle, pageTitle } from '../ui/title.ts';
import { forgetFeeds } from './forgetFeeds.ts';
import { TopicChoice } from './TopicChoice.tsx';

/** What the recommendations know from the user directly, and the way to change it. */
export function InterestsPage() {
  const t = useMessages();
  const videos = useInfiniteQuery(hiddenVideosQuery);
  const channels = useInfiniteQuery(hiddenChannelsQuery);
  return (
    <main className="page interests">
      <title>{pageTitle(t.interests.title)}</title>
      <PageHead title={t.interests.title} />
      <section aria-labelledby="topics-heading">
        <h2 id="topics-heading">{t.interests.topics}</h2>
        <Topics />
      </section>
      <section aria-labelledby="hidden-videos-heading">
        <h2 id="hidden-videos-heading">{t.interests.hiddenVideos}</h2>
        <HiddenList list={videos} empty={t.interests.noHiddenVideos}>
          {(video) => (
            <li key={video.id} className="hidden-item">
              <div className="hidden-picture">
                <Thumbnail video={video} />
              </div>
              <div className="hidden-text">
                <Link to={cardUrl(video)}>{video.title}</Link>
                <p>{video.channel.title}</p>
              </div>
              <BringBack
                name={video.title}
                send={() =>
                  unwrap(
                    api.DELETE('/me/hidden-videos/{videoId}', {
                      params: { path: { videoId: video.id } },
                    }),
                  )
                }
              />
            </li>
          )}
        </HiddenList>
      </section>
      <section aria-labelledby="hidden-channels-heading">
        <h2 id="hidden-channels-heading">{t.interests.hiddenChannels}</h2>
        <HiddenList list={channels} empty={t.interests.noHiddenChannels}>
          {(channel) => (
            <li key={channel.id} className="hidden-item">
              <Avatar name={channel.title} />
              <div className="hidden-text">
                <Link to={`/channels/${channel.id}`}>{channel.title}</Link>
                <p>@{channel.handle}</p>
              </div>
              <BringBack
                name={channel.title}
                send={() =>
                  unwrap(
                    api.DELETE('/me/hidden-channels/{channelId}', {
                      params: { path: { channelId: channel.id } },
                    }),
                  )
                }
              />
            </li>
          )}
        </HiddenList>
      </section>
      <section aria-labelledby="reset-heading">
        <h2 id="reset-heading">{t.interests.reset}</h2>
        <Reset />
      </section>
    </main>
  );
}

function Topics() {
  const t = useMessages();
  const categories = useQuery(categoriesQuery);
  const topics = useQuery(topicsQuery);
  const error = categories.error ?? topics.error;
  if (error) {
    return (
      <p role="alert" className="form-error">
        {errorMessage(error)(t)}
      </p>
    );
  }
  if (!categories.data || !topics.data) return <p role="status">{t.auth.loadingTopics}</p>;
  return <TopicsForm categories={categories.data} saved={topics.data} />;
}

function TopicsForm({ categories, saved }: { categories: Category[]; saved: number[] }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const [chosen, setChosen] = useState<ReadonlySet<number>>(new Set(saved));
  const save = useMutation({
    mutationFn: (categoryIds: number[]) =>
      unwrap(api.PUT('/me/categories', { body: { categoryIds } })),
    onSuccess: (_data, categoryIds) => {
      queryClient.setQueryData(topicsQuery.queryKey, categoryIds);
      forgetFeeds(queryClient);
    },
    onError: (error) => {
      recover401(error);
    },
  });
  const isSame = chosen.size === saved.length && saved.every((id) => chosen.has(id));

  return (
    <>
      <TopicChoice
        categories={categories}
        chosen={chosen}
        onChange={(changed) => {
          setChosen(changed);
          save.reset();
        }}
      />
      <button
        type="button"
        className="button"
        // Keeps the focus after the click, unlike a disabled button.
        aria-disabled={isSame || save.isPending}
        onClick={() => {
          if (!isSame && !save.isPending) save.mutate([...chosen]);
        }}
      >
        {t.auth.saveTopics}
      </button>
      <div role="status">{save.isSuccess && <p>{t.interests.topicsSaved}</p>}</div>
      <div role="alert">
        {save.error && <p className="form-error">{errorMessage(save.error)(t)}</p>}
      </div>
    </>
  );
}

type HiddenListProps<T> = {
  list: UseInfiniteQueryResult<InfiniteData<{ items: T[] }>>;
  empty: string;
  children: (item: T) => ReactNode;
};

function HiddenList<T>({ list, empty, children }: HiddenListProps<T>) {
  const t = useMessages();
  const items = list.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <>
      {list.isPending && <p role="status">{t.interests.loading}</p>}
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      {list.data && items.length === 0 && <p className="hidden-empty">{empty}</p>}
      {items.length > 0 && <ul className="hidden-list">{items.map(children)}</ul>}
      {list.hasNextPage && (
        <button
          type="button"
          className="button button-quiet"
          disabled={list.isFetchingNextPage}
          onClick={() => void list.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </>
  );
}

function BringBack({ name, send }: { name: string; send: () => Promise<unknown> }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const bring = useMutation({
    mutationFn: send,
    onSuccess: () => {
      focusTitle(); // the row with the button disappears
      forgetFeeds(queryClient);
    },
    onError: (error) => {
      recover401(error);
    },
  });
  return (
    <div>
      <button
        type="button"
        className="link-button"
        aria-label={t.interests.bringBack(name)}
        disabled={bring.isPending || bring.isSuccess}
        onClick={() => bring.mutate()}
      >
        {t.interests.bring}
      </button>
      <div role="alert">
        {bring.error && <p className="form-error">{errorMessage(bring.error)(t)}</p>}
      </div>
    </div>
  );
}

function Reset() {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const [isDone, setDone] = useState(false);
  return (
    <>
      <p>{t.interests.resetLead}</p>
      <ConfirmButton
        label={t.interests.reset}
        confirmLabel={t.interests.resetConfirm}
        question={t.interests.resetQuestion}
        text={t.interests.resetText}
        isDanger
        onConfirm={async () => {
          try {
            await unwrap(api.POST('/me/feed-reset'));
          } catch (error) {
            return recover401(error) ? null : errorMessage(error);
          }
          return undefined;
        }}
        onDone={() => {
          forgetFeeds(queryClient);
          setDone(true);
        }}
      />
      <div role="status">
        {isDone && (
          <p>
            {t.interests.resetDone((text) => (
              <Link to="/">{text}</Link>
            ))}
          </p>
        )}
      </div>
    </>
  );
}
