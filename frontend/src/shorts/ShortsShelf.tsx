import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { shortsShelfQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { ShortCard } from './ShortCard.tsx';

/** A row of short videos among the ordinary ones. Without them there is no row. */
export function ShortsShelf() {
  const t = useMessages();
  const { data: items, isPending } = useQuery(shortsShelfQuery);
  if (isPending) {
    // Keeps the place, so the videos below do not jump.
    return (
      <li className="shorts-shelf" aria-hidden="true">
        <div className="shorts-shelf-head skeleton" />
        <div className="shorts-row">
          {Array.from({ length: 8 }, (_, i) => (
            <div key={i} className="card short-card">
              <div className="thumbnail skeleton" />
              <div className="skeleton" />
            </div>
          ))}
        </div>
      </li>
    );
  }
  if (!items?.length) return null;
  return (
    <li className="shorts-shelf">
      <h2 className="shorts-shelf-head">
        <Link to="/shorts">{t.shorts.title}</Link>
      </h2>
      <ul className="shorts-row">
        {items.map(({ video }) => (
          <ShortCard key={video.id} video={video} source="home" heading="h3" />
        ))}
      </ul>
    </li>
  );
}
