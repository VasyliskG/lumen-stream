import { useQuery } from '@tanstack/react-query';
import type { Ref } from 'react';
import { Link } from 'react-router';
import type { Short } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { LikeButton } from '../social/LikeButton.tsx';
import { ReportButton } from '../social/ReportButton.tsx';
import { SubscribeButton } from '../social/SubscribeButton.tsx';
import { Avatar } from '../ui/Avatar.tsx';
import { Icon } from '../ui/Icon.tsx';
import { showToast } from '../ui/showToast.ts';
import { Description } from '../watch/Description.tsx';
import { shortUrl } from './shortUrl.ts';

type Props = {
  item: Short;
  commentsButton: Ref<HTMLButtonElement> | undefined;
  areCommentsOpen: boolean;
  onComments: () => void;
};

/** The name of a short video and what the viewer can do with it. */
export function ShortDetails({ item, commentsButton, areCommentsOpen, onComments }: Props) {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  const { video, description, likeCount, isLiked, commentCount, isSubscribed } = item;
  const { id, title, channel } = video;

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(window.location.origin + shortUrl(id));
      showToast((t) => t.shorts.linkCopied);
    } catch {
      showToast((t) => t.shorts.linkNotCopied);
    }
  }

  return (
    <div className="short-frame">
      <div className="short-text">
        <div className="short-channel">
          <Avatar name={channel.title} />
          <Link to={`/channels/${channel.id}`}>{channel.title}</Link>
          <SubscribeButton channelId={channel.id} isSubscribed={isSubscribed} />
        </div>
        <h2>{title}</h2>
        {description && <Description text={description} />}
      </div>
      <div className="short-actions" role="group" aria-label={t.watch.actions}>
        <LikeButton video={{ id, likeCount, isLiked }} />
        <button
          ref={commentsButton}
          type="button"
          className="toggle"
          aria-label={t.shorts.comments(commentCount)}
          aria-expanded={areCommentsOpen}
          onClick={onComments}
        >
          <Icon name="comment" />
          {t.format.number(commentCount)}
        </button>
        <button type="button" className="toggle" onClick={() => void copyLink()}>
          <Icon name="link" />
          <span className="toggle-label">{t.shorts.link}</span>
        </button>
        {user?.channelId !== channel.id && (
          <ReportButton contentType="video" contentId={id} className="toggle" />
        )}
      </div>
    </div>
  );
}
