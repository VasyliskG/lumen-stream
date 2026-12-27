import { Link } from 'react-router';
import { useMessages } from '../i18n/context.ts';
import { Tabs } from '../ui/Tabs.tsx';

type Props = {
  videoId: string;
  title: string;
  /** A video that nobody can watch yet has no statistics. */
  hasStats: boolean;
};

/** The top of the pages about one video. */
export function VideoHead({ videoId, title, hasStats }: Props) {
  const t = useMessages();
  const page = `/studio/videos/${videoId}`;
  return (
    <>
      <p>
        <Link to="/studio">{t.studio.toList}</Link>
      </p>
      <h1 className="studio-title">{title}</h1>
      {hasStats && (
        <Tabs
          label={title}
          tabs={[
            { to: page, text: t.studio.editing, end: true },
            { to: `${page}/stats`, text: t.studio.stats.title },
          ]}
        />
      )}
    </>
  );
}
