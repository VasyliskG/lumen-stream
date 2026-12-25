import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { unreadQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { useLive } from '../live/useLive.ts';

const maxShown = 99;
const pollInterval = 60_000;

/** The link in the header with the number of unread notifications. */
export function NotificationsLink() {
  const t = useMessages();
  const isLive = useLive();
  const { data: unread } = useQuery({
    ...unreadQuery,
    refetchInterval: isLive ? false : pollInterval,
  });
  // A screen reader hears only about growth, not the number on every page.
  const [known, setKnown] = useState(unread);
  const [announced, setAnnounced] = useState(0);
  if (unread !== undefined && unread !== known) {
    setKnown(unread);
    setAnnounced(known !== undefined && unread > known ? unread : 0);
  }
  const shown = (n: number) => (n > maxShown ? `${maxShown}+` : String(n));

  return (
    <>
      <Link
        to="/notifications"
        className="header-item"
        aria-label={unread ? t.notifications.linkWithUnread(shown(unread)) : t.notifications.title}
      >
        <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
          <path d="M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15zM10 20.5a2 2 0 0 0 4 0" />
        </svg>
        <span className="header-label">{t.notifications.title}</span>
        {!!unread && (
          <span className="badge" aria-hidden="true">
            {shown(unread)}
          </span>
        )}
      </Link>
      <span role="status" className="visually-hidden">
        {announced > 0 && t.notifications.linkWithUnread(shown(announced))}
      </span>
    </>
  );
}
