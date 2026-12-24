import { formatMegabytes } from '../ui/format.ts';
import { uploads, useUpload } from './uploads.ts';

/** The progress of a running upload, or the reason why it stopped. */
export function UploadProgress({ videoId }: { videoId: string }) {
  const upload = useUpload(videoId);
  if (!upload) return null;
  const { file, progress, error } = upload;

  if (error) {
    return (
      <div className="upload" role="alert">
        <p className="form-error">{error}</p>
        <div className="upload-actions">
          <button
            type="button"
            className="link-button"
            onClick={() => {
              uploads.retry(videoId);
            }}
          >
            Спробувати ще раз
          </button>
          <button type="button" className="link-button" onClick={() => uploads.cancel(videoId)}>
            Скасувати
          </button>
        </div>
      </div>
    );
  }
  return (
    <div className="upload">
      <progress value={progress} aria-label={`Завантаження файлу ${file.name}`} />
      <div className="upload-actions">
        <span className="upload-size">
          {progress < 1
            ? `${formatMegabytes(progress * file.size)} із ${formatMegabytes(file.size)}`
            : 'Перевіряємо файл…'}
        </span>
        <button type="button" className="link-button" onClick={() => uploads.cancel(videoId)}>
          Скасувати
        </button>
      </div>
    </div>
  );
}
