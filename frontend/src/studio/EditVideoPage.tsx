import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState, type ChangeEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import { api, ApiError, unwrap, type StudioVideo, type VideoInput } from '../api/client.ts';
import { studioKey, studioVideoQuery } from '../api/queries.ts';
import { useLive } from '../live/useLive.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { AppealBox } from '../social/AppealBox.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { pageTitle } from '../ui/title.ts';
import { canWatch, needsFile, waitingHint } from './status.ts';
import { UploadProgress } from './UploadProgress.tsx';
import { acceptedFiles, checkFile, uploads, useUpload } from './uploads.ts';
import { validateVideo } from './validation.ts';
import { VideoFields } from './VideoFields.tsx';
import { VideoHead } from './VideoHead.tsx';
import { readVideo, videoFailure } from './videoInput.ts';
import { VideoPath } from './VideoPath.tsx';
import { VideoPreview } from './VideoPreview.tsx';
import { VideoStatus } from './VideoStatus.tsx';

export function EditVideoPage() {
  const t = useMessages();
  const { videoId = '' } = useParams();
  const isLive = useLive();
  const {
    data: video,
    error,
    isPending,
  } = useQuery({
    ...studioVideoQuery(videoId),
    ...(isLive && { refetchInterval: false }),
  });

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  return (
    <main className="page page-wide">
      <title>{pageTitle(video?.title ?? t.common.video)}</title>
      {!video && (
        <p>
          <Link to="/studio">{t.studio.toList}</Link>
        </p>
      )}
      {isPending && <p role="status">{t.common.loadingVideo}</p>}
      <div role="alert">
        {error && !video && <p className="form-error">{errorMessage(error)(t)}</p>}
      </div>
      {video && <Editor key={video.id} video={video} />}
    </main>
  );
}

function Editor({ video }: { video: StudioVideo }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const [saved, setSaved] = useState(false);
  const [typed, setTyped] = useState<VideoInput>(video);
  const upload = useUpload(video.id);

  async function save(body: VideoInput): Promise<FormFailure<VideoInput> | undefined> {
    setSaved(false);
    try {
      const updated = await unwrap(
        api.PUT('/studio/videos/{videoId}', { params: { path: { videoId: video.id } }, body }),
      );
      await queryClient.invalidateQueries({ queryKey: studioKey, refetchType: 'none' });
      queryClient.setQueryData(studioVideoQuery(video.id).queryKey, updated);
      setSaved(true);
      return undefined;
    } catch (error) {
      return videoFailure(error);
    }
  }

  return (
    <>
      <VideoHead videoId={video.id} title={video.title} hasStats={canWatch(video.status)} />
      <div className="studio-state">
        <div role="status">
          <VideoStatus video={video} />
        </div>
        {video.status === 'rejected' && <AppealBox contentType="video" contentId={video.id} />}
        <UploadProgress videoId={video.id} />
        {canWatch(video.status) && <Link to={`/videos/${video.id}`}>{t.studio.watch}</Link>}
      </div>
      {video.status !== 'published' && (
        <VideoPath status={video.status} hint={upload ? undefined : waitingHint(t, video.status)} />
      )}
      <NewFile video={video} />

      <div className="beside">
        <div onChange={(event) => setTyped(readForm(event) ?? typed)}>
          <Form<VideoInput>
            submitLabel={t.common.saveChanges}
            read={readVideo}
            validate={validateVideo}
            onSubmit={save}
            actions={<span role="status">{saved && t.common.saved}</span>}
          >
            {(errors) => (
              <>
                <VideoFields errors={errors} video={video} />
                {canWatch(video.status) && <p className="field-hint">{t.studio.checkedAgain}</p>}
              </>
            )}
          </Form>
        </div>
        <VideoPreview video={video} input={typed} />
      </div>
      <DeleteVideo video={video} />
    </>
  );
}

function readForm({ target }: ChangeEvent<HTMLElement>): VideoInput | undefined {
  const form = target.closest('form');
  return form ? readVideo(new FormData(form)) : undefined;
}

/** Sends the first file or a replacement after a failure. */
function NewFile({ video }: { video: StudioVideo }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const upload = useUpload(video.id);
  const [file, setFile] = useState<File | null>(null);
  if (!needsFile(video.status) || upload) return null;

  const refresh = () => void queryClient.invalidateQueries({ queryKey: studioKey });
  return (
    <Form<{ file: File | null }>
      submitLabel={t.studio.uploadFile}
      read={() => ({ file })}
      validate={(form) => {
        const error = checkFile(form.file);
        return error ? { file: error } : {};
      }}
      onSubmit={(form) => {
        if (form.file) void uploads.start(video.id, form.file, refresh);
        return Promise.resolve(undefined);
      }}
    >
      {(errors) => (
        <Field
          label={video.status === 'failed' ? t.studio.otherFile : t.studio.file}
          name="file"
          type="file"
          accept={acceptedFiles}
          hint={t.studio.fileHint}
          error={errors.file}
          onChange={({ target }) => setFile(target.files?.[0] ?? null)}
        />
      )}
    </Form>
  );
}

function DeleteVideo({ video }: { video: StudioVideo }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const dialog = useRef<HTMLDialogElement>(null);
  const remove = useMutation({
    mutationFn: () =>
      unwrap(api.DELETE('/studio/videos/{videoId}', { params: { path: { videoId: video.id } } })),
    onSuccess: async () => {
      uploads.cancel(video.id);
      await navigate('/studio', { replace: true });
      queryClient.removeQueries({ queryKey: studioVideoQuery(video.id).queryKey });
      await queryClient.invalidateQueries({ queryKey: studioKey });
    },
  });

  return (
    <>
      <button
        type="button"
        className="link-button danger"
        onClick={() => dialog.current?.showModal()}
      >
        {t.studio.deleteVideo}
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby="delete-title">
        <h2 id="delete-title">{t.studio.deleteQuestion(video.title)}</h2>
        <p>{t.studio.deleteText}</p>
        <div role="alert">
          {remove.error && <p className="form-error">{errorMessage(remove.error)(t)}</p>}
        </div>
        <div className="form-actions">
          <button
            type="button"
            className="button button-danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.common.delete}
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            {t.common.keep}
          </button>
        </div>
      </dialog>
    </>
  );
}
