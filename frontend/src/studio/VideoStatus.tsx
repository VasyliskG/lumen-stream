import type { StudioVideo } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Status } from '../ui/Status.tsx';
import { explainReason } from './status.ts';
import { useUpload } from './uploads.ts';

/** A lamp and a label: the lamp is lit when the video is public. */
export function VideoStatus({ video }: { video: StudioVideo }) {
  const t = useMessages();
  const upload = useUpload(video.id);
  const sending = upload && !upload.error;
  const reason = explainReason(t, video);
  return (
    <>
      <Status status={sending ? 'processing' : video.status}>
        {sending ? t.studio.uploading : t.studio.statuses[video.status]}
      </Status>
      {reason && !upload && <p className="status-reason">{reason}</p>}
    </>
  );
}
