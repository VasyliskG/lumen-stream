import type { StudioVideo } from '../api/client.ts';
import { explainReason, statusLabels } from './status.ts';
import { useUpload } from './uploads.ts';

/** A lamp and a label: the lamp is lit when the video is public. */
export function VideoStatus({ video }: { video: StudioVideo }) {
  const upload = useUpload(video.id);
  const sending = upload && !upload.error;
  const reason = explainReason(video);
  return (
    <>
      <p className={`status status-${sending ? 'processing' : video.status}`}>
        {sending ? 'Файл завантажується' : statusLabels[video.status]}
      </p>
      {reason && !upload && <p className="status-reason">{reason}</p>}
    </>
  );
}
