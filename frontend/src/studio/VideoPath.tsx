import type { VideoStatus } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';

const steps = ['upload', 'processing', 'check', 'publication'] as const;

const stepOf: Record<VideoStatus, number> = {
  awaiting_upload: 0,
  uploaded: 1,
  processing: 1,
  failed: 1,
  moderation: 2,
  review: 2,
  rejected: 2,
  published: steps.length,
};

type Props = {
  status: VideoStatus;
  /** What to wait for and whether the tab can be closed. */
  hint?: string;
};

/** The way of a video from a file to the site. */
export function VideoPath({ status, hint }: Props) {
  const t = useMessages();
  const current = stepOf[status];
  const isStopped = status === 'failed' || status === 'rejected';
  return (
    <div className="path">
      <ol className="path-steps" aria-label={t.studio.path}>
        {steps.map((step, i) => (
          <li
            key={step}
            className={i < current ? 'path-done' : i === current && isStopped ? 'path-stopped' : ''}
            aria-current={i === current ? 'step' : undefined}
          >
            {t.studio.steps[step]}
          </li>
        ))}
      </ol>
      <p role="status">{hint}</p>
    </div>
  );
}
