import { useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { api, unwrap, type VideoInput } from '../api/client.ts';
import { studioKey } from '../api/queries.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FieldErrors, type FormFailure } from '../ui/Form.tsx';
import { onlyErrors } from '../ui/validate.ts';
import { acceptedFiles, checkFile, uploads } from './uploads.ts';
import { validateVideo } from './validation.ts';
import { VideoFields } from './VideoFields.tsx';
import { readVideo, videoFailure } from './videoInput.ts';

type NewVideo = VideoInput & { file: File | null; rights: boolean };

/** "my-trip_2026.mp4" becomes "my trip 2026". */
function titleFrom(file: File): string {
  return file.name
    .replace(/\.[^.]+$/, '')
    .replace(/[_-]+/g, ' ')
    .trim()
    .slice(0, 120);
}

export function NewVideoPage() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const fields = useRef<HTMLDivElement>(null);
  const [file, setFile] = useState<File | null>(null);

  function choose(chosen: File | null) {
    setFile(chosen);
    const title = fields.current?.querySelector<HTMLInputElement>('input[name=title]');
    if (chosen && title && !title.value) title.value = titleFrom(chosen);
  }

  async function create(form: NewVideo): Promise<FormFailure<NewVideo> | undefined> {
    const { title, description, categoryId, tags } = form;
    try {
      const video = await unwrap(
        api.POST('/studio/videos', { body: { title, description, categoryId, tags } }),
      );
      const refresh = () => void queryClient.invalidateQueries({ queryKey: studioKey });
      if (form.file) void uploads.start(video.id, form.file, refresh);
      refresh();
      await navigate('/studio');
      return undefined;
    } catch (error) {
      return videoFailure(error);
    }
  }

  return (
    <main className="page">
      <title>Нове відео — lumen-stream</title>
      <h1>Нове відео</h1>
      <Form<NewVideo>
        submitLabel="Завантажити"
        read={(data) => ({
          ...readVideo(data),
          file,
          rights: data.get('rights') === 'on',
        })}
        validate={(form): FieldErrors<NewVideo> =>
          onlyErrors({
            file: checkFile(form.file),
            ...validateVideo(form),
            rights: form.rights
              ? undefined
              : 'Підтвердьте права: без цього відео не можна завантажити',
          })
        }
        onSubmit={create}
        actions={<Link to="/studio">Скасувати</Link>}
      >
        {(errors) => (
          <>
            <Field
              label="Файл"
              name="file"
              type="file"
              accept={acceptedFiles}
              hint="MP4, MOV, WebM або MKV до 500 МБ і 15 хвилин. Файл можна перетягнути сюди."
              error={errors.file}
              onChange={({ target }) => choose(target.files?.[0] ?? null)}
            />
            <div ref={fields} className="form-group">
              <VideoFields errors={errors} />
            </div>
            <div>
              <label className="check">
                <input
                  type="checkbox"
                  name="rights"
                  aria-invalid={errors.rights ? true : undefined}
                  aria-describedby={errors.rights ? 'rights-error' : undefined}
                />
                <span>Я маю права на це відео або воно має вільну ліцензію</span>
              </label>
              {errors.rights && (
                <p id="rights-error" className="field-error">
                  {errors.rights}
                </p>
              )}
            </div>
          </>
        )}
      </Form>
    </main>
  );
}
