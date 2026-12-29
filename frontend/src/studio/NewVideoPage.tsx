import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { Link, useLoaderData, useNavigate } from 'react-router';
import type { StudioVideo, VideoInput } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { ConfirmEmailNotice } from '../auth/ConfirmEmailNotice.tsx';
import { useMessages } from '../i18n/context.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FieldErrors, type FormFailure } from '../ui/Form.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { onlyErrors } from '../ui/validate.ts';
import { Draft, titleFrom } from './draft.ts';
import { UploadProgress } from './UploadProgress.tsx';
import { acceptedFiles, checkFile, useUpload } from './uploads.ts';
import { useFileDrop } from './useFileDrop.ts';
import { validateVideo } from './validation.ts';
import { VideoFields } from './VideoFields.tsx';
import { VideoPath } from './VideoPath.tsx';
import { readVideo, videoFailure } from './videoInput.ts';

/** Without a description and tags nobody has filled in the form, and the category is
 * only the first one of the list, see Draft. */
function writtenBefore({ title, description, categoryId, tags }: StudioVideo): Partial<VideoInput> {
  return description || tags.length > 0 ? { title, description, categoryId, tags } : { title };
}

type NewVideo = VideoInput & { file: File | null; rights: boolean };

/** The form of a new video, or of a draft from the list, see openDraft. */
export function NewVideoPage() {
  const video = useLoaderData<StudioVideo | null>();
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  if (user?.mustConfirmEmail) {
    return (
      <main className="page">
        <title>{pageTitle(t.studio.newVideo)}</title>
        <PageHead title={t.studio.newVideo} back={{ to: '/studio', text: t.studio.toList }} />
        <ConfirmEmailNotice reason={t.account.confirmToUpload} />
      </main>
    );
  }
  // "Add video" in the header leads from a draft to the same page.
  return <NewVideoForm key={video?.id} video={video} />;
}

function NewVideoForm({ video }: { video: StudioVideo | null }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const page = useRef<HTMLElement>(null);
  const [draft] = useState(() => new Draft(queryClient, video?.id));
  const [file, setFile] = useState<File | null>(null);
  const [videoId, setVideoId] = useState(video?.id);
  const upload = useUpload(videoId ?? '');
  const isDropping = useFileDrop(page);

  useEffect(() => () => void draft.discard(), [draft]);

  function choose(chosen: File | null) {
    setFile(chosen);
    const title = page.current?.querySelector<HTMLInputElement>('input[name=title]');
    if (chosen && title && !title.value) title.value = titleFrom(chosen);
    // The form shows what is wrong with the file when the author sends it.
    void draft.send(checkFile(chosen) ? null : chosen).then(setVideoId);
  }

  async function create(form: NewVideo): Promise<FormFailure<NewVideo> | undefined> {
    const { title, description, categoryId, tags } = form;
    if (!form.file) return undefined; // validate has already refused it
    try {
      await draft.save({ title, description, categoryId, tags }, form.file);
      await navigate('/studio');
      return undefined;
    } catch (error) {
      return videoFailure(error);
    }
  }

  const hint = !upload
    ? video
      ? t.studio.waiting.draft
      : t.studio.waiting.file
    : upload.error
      ? undefined
      : upload.isSent
        ? t.studio.waiting.form
        : t.studio.waiting.fileAndForm;

  return (
    <main ref={page} className={`page${isDropping ? ' page-dropping' : ''}`}>
      <title>{pageTitle(t.studio.newVideo)}</title>
      <PageHead title={t.studio.newVideo} back={{ to: '/studio', text: t.studio.toList }} />
      <VideoPath status="awaiting_upload" hint={hint} />
      <Form<NewVideo>
        submitLabel={t.studio.sendVideo}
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
            {videoId && <UploadProgress videoId={videoId} isDraft />}
            <VideoFields errors={errors} video={video ? writtenBefore(video) : undefined} />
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
