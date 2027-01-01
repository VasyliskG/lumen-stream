import { Link } from 'react-router';
import type { QueueItem } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { causesOf, summaryOf } from './findings.ts';

type Props = {
  items: QueueItem[];
  /** The item on the right, or the first one if none is chosen. */
  shownId?: string;
  /** Another address replaces the current one: "Back" leads to the list. */
  isOpen: boolean;
  addressOf: (id: string) => string;
  onOpen: (id: string) => void;
};

/** What waits for a decision, the oldest first. */
export function QueueList({ items, shownId, isOpen, addressOf, onOpen }: Props) {
  const t = useMessages();
  return (
    <ul className="queue" aria-label={t.moderation.queue}>
      {items.map((item) => (
        <li key={item.id}>
          <Link
            id={`queue-${item.id}`}
            className="queue-link"
            to={addressOf(item.id)}
            replace={isOpen}
            preventScrollReset
            aria-current={item.id === shownId ? 'true' : undefined}
            onClick={() => onOpen(item.id)}
          >
            <span className="queue-causes">
              {causesOf(item).map((cause) => (
                <span key={cause} className={`cause cause-${cause}`}>
                  {t.moderation.causes[cause]}
                </span>
              ))}
            </span>
            <span className="queue-name">{nameOf(item) ?? t.moderation.untitled}</span>
            <span className="queue-summary">{summaryOf(t, item)}</span>
            <span className="queue-facts">
              <span>
                {item.contentType === 'comment'
                  ? t.moderation.comment
                  : t.moderation.contentTypes[item.contentType]}
              </span>
              <time dateTime={item.createdAt}>
                {t.moderation.waitsSince(t.format.ago(item.createdAt))}
              </time>
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** A comment, a post and subtitles have no title, their own words tell them from the others. */
const nameOf = ({ contentType, texts }: QueueItem) => {
  const hasTitle = !['comment', 'post', 'subtitles'].includes(contentType);
  return texts.find(({ label }) => label === (hasTitle ? 'title' : contentType))?.text;
};
