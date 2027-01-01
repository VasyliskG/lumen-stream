import { useEffect, useRef } from 'react';
import { useMessages } from '../i18n/context.ts';
import { Icon } from '../ui/Icon.tsx';
import type { ImageDraft } from './imageUploads.ts';

type Props = { images: ImageDraft[]; onRemove: (key: string) => void };

/** The chosen images under the text of the form. */
export function ImageDrafts({ images, onRemove }: Props) {
  const t = useMessages();
  return (
    <ul className="image-drafts" aria-label={t.community.images}>
      {images.map(({ key, url, file, id, progress, error }, i) => (
        <li key={key}>
          <div className="image-draft">
            {file ? (
              <FilePicture file={file} />
            ) : url ? (
              <img src={url} alt="" />
            ) : (
              <Icon name="image" />
            )}
            <button
              type="button"
              className="icon-button image-draft-remove"
              aria-label={t.community.removeImage(i + 1)}
              onClick={() => onRemove(key)}
            >
              <Icon name="close" />
            </button>
          </div>
          {!id && !error && (
            <progress value={progress} aria-label={t.community.sendingImage(i + 1)} />
          )}
          <div role="alert">{error && <p className="field-error">{error(t)}</p>}</div>
        </li>
      ))}
    </ul>
  );
}

const pictureWidth = 320;

/** Draws the file itself: the security policy of the site has no blob: for images. */
function FilePicture({ file }: { file: File }) {
  const canvas = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    let isGone = false;
    async function draw() {
      const bitmap = await createImageBitmap(file);
      const element = canvas.current;
      if (element && !isGone) {
        const scale = Math.min(1, pictureWidth / bitmap.width);
        element.width = Math.max(1, Math.round(bitmap.width * scale));
        element.height = Math.max(1, Math.round(bitmap.height * scale));
        element.getContext('2d')?.drawImage(bitmap, 0, 0, element.width, element.height);
      }
      bitmap.close();
    }
    // A file that the browser cannot draw is checked by the server.
    draw().catch(() => undefined);
    return () => {
      isGone = true;
    };
  }, [file]);

  return <canvas ref={canvas} aria-hidden="true" />;
}
