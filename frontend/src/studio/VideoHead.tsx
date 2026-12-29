import type { ReactNode } from 'react';
import { useMessages } from '../i18n/context.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { Tabs } from '../ui/Tabs.tsx';

type Props = {
  videoId: string;
  title: string;
  /** A video that nobody can watch yet has no statistics and subtitles. */
  hasStats: boolean;
  actions?: ReactNode;
};

/** The top of the pages about one video. */
export function VideoHead({ videoId, title, hasStats, actions }: Props) {
  const t = useMessages();
  const page = `/studio/videos/${videoId}`;
  return (
    <PageHead
      title={title}
      back={{ to: '/studio', text: t.studio.toList }}
      actions={actions}
      tabs={
        hasStats && (
          <Tabs
            label={title}
            tabs={[
              { to: page, text: t.studio.editing, end: true },
              { to: `${page}/subtitles`, text: t.studio.subtitles.title },
              { to: `${page}/stats`, text: t.studio.stats.title },
            ]}
          />
        )
      }
    />
  );
}
