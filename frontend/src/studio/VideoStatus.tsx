import type { StudioVideo } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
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
      <p className={`status status-${sending ? 'processing' : video.status}`}>
        {sending ? t.studio.uploading : t.studio.statuses[video.status]}
      </p>
      {reason && !upload && <p className="status-reason">{reason}</p>}
    </>
  );
}
