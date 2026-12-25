import { useMessages } from '../i18n/context.ts';
import { uploads, useUpload } from './uploads.ts';

/** The progress of a running upload, or the reason why it stopped. */
export function UploadProgress({ videoId }: { videoId: string }) {
  const t = useMessages();
  const upload = useUpload(videoId);
  if (!upload) return null;
  const { file, progress, error } = upload;

  if (error) {
    return (
      <div className="upload" role="alert">
        <p className="form-error">{error(t)}</p>
        <div className="upload-actions">
          <button
            type="button"
            className="link-button"
            onClick={() => {
              uploads.retry(videoId);
            }}
          >
            {t.common.tryAgain}
          </button>
          <button type="button" className="link-button" onClick={() => uploads.cancel(videoId)}>
            {t.common.cancel}
          </button>
        </div>
      </div>
    );
  }
  return (
    <div className="upload">
      <progress value={progress} aria-label={t.studio.uploadOf(file.name)} />
      <div className="upload-actions">
        <span className="upload-size">
          {progress < 1
            ? t.studio.uploadedPart(
                t.format.megabytes(progress * file.size),
                t.format.megabytes(file.size),
              )
            : t.studio.checkingFile}
        </span>
        <button type="button" className="link-button" onClick={() => uploads.cancel(videoId)}>
          {t.common.cancel}
        </button>
      </div>
    </div>
  );
}
