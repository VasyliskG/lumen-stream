import { useMessages } from '../i18n/context.ts';
import { uploads, useUpload } from './uploads.ts';

type Props = {
  videoId: string;
  /** The form of the video is still open: it cancels the upload and explains it itself. */
  isDraft?: boolean;
};

/** The progress of a running upload, or the reason why it stopped. */
export function UploadProgress({ videoId, isDraft = false }: Props) {
  const t = useMessages();
  const upload = useUpload(videoId);
  if (!upload) return null;
  const { file, progress, isSent, error } = upload;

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
          {!isDraft && (
            <button type="button" className="link-button" onClick={() => uploads.cancel(videoId)}>
              {t.common.cancel}
            </button>
          )}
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
            : isDraft && isSent
              ? t.studio.fileSent
              : t.studio.checkingFile}
        </span>
        {!isDraft && (
          <button type="button" className="link-button" onClick={() => uploads.cancel(videoId)}>
            {t.common.cancel}
          </button>
        )}
      </div>
      {!isDraft && <p className="field-hint">{t.studio.keepTab}</p>}
    </div>
  );
}
