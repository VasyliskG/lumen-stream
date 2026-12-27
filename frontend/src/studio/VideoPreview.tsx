import { useQuery } from '@tanstack/react-query';
import type { StudioVideo, VideoInput } from '../api/client.ts';
import { channelQuery, meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { Preview } from './Preview.tsx';

type Props = { video: StudioVideo; input: Pick<VideoInput, 'title' | 'description' | 'tags'> };

/** The card of the catalog with the texts from the form. */
export function VideoPreview({ video, input }: Props) {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  const channelId = user?.channelId;
  const { data: channel } = useQuery({
    ...channelQuery(channelId ?? ''),
    enabled: Boolean(channelId),
  });
  return (
    <Preview>
      <div className="card">
        <Thumbnail video={video} />
        <p className="preview-name">{input.title || t.studio.noTitle}</p>
        <div className="card-about">
          {channel && <Avatar name={channel.title} />}
          <div>
            {channel && <p className="card-channel">{channel.title}</p>}
            <p className="card-facts">
              <span>{t.common.views(video.viewCount)}</span>
              {video.publishedAt && <span>{t.format.ago(video.publishedAt)}</span>}
            </p>
          </div>
        </div>
      </div>
      {input.description && <p className="preview-text">{input.description}</p>}
      {input.tags.length > 0 && (
        <p className="preview-tags">{input.tags.map((tag) => `#${tag}`).join(' ')}</p>
      )}
    </Preview>
  );
}
