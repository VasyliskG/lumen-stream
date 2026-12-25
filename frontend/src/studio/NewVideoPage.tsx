import { useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { api, unwrap, type VideoInput } from '../api/client.ts';
import { studioKey } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FieldErrors, type FormFailure } from '../ui/Form.tsx';
import { pageTitle } from '../ui/title.ts';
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
  const t = useMessages();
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
      <title>{pageTitle(t.studio.newVideo)}</title>
      <h1>{t.studio.newVideo}</h1>
      <Form<NewVideo>
        submitLabel={t.studio.upload}
        read={(data) => ({
          ...readVideo(data),
          file,
          rights: data.get('rights') === 'on',
        })}
        validate={(form): FieldErrors<NewVideo> =>
          onlyErrors({
            file: checkFile(form.file),
            ...validateVideo(form),
            rights: form.rights ? undefined : (t) => t.studio.rightsRequired,
          })
        }
        onSubmit={create}
        actions={<Link to="/studio">{t.common.cancel}</Link>}
      >
        {(errors) => (
          <>
            <Field
              label={t.studio.file}
              name="file"
              type="file"
              accept={acceptedFiles}
              hint={t.studio.fileDropHint}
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
                <span>{t.studio.rights}</span>
              </label>
              {errors.rights && (
                <p id="rights-error" className="field-error">
                  {errors.rights(t)}
                </p>
              )}
            </div>
          </>
        )}
      </Form>
    </main>
  );
}
