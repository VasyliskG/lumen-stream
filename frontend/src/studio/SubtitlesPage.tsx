import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState, type RefObject, type SubmitEvent } from 'react';
import { useParams } from 'react-router';
import { api, ApiError, unwrap, type Subtitles } from '../api/client.ts';
import { studioVideoQuery, subtitlesQuery, videoQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { reasonText } from '../ui/reasonText.ts';
import { Status } from '../ui/Status.tsx';
import { pageTitle } from '../ui/title.ts';
import { play } from '../watch/playback.ts';
import { fitsScreen, maxRowLength } from './subtitleText.ts';
import { VideoHead } from './VideoHead.tsx';

/** The author corrects the recognized text and decides whether viewers see it. */
export function SubtitlesPage() {
  const t = useMessages();
  const { videoId = '' } = useParams();
  const { data: subtitles, error, isPending } = useQuery(subtitlesQuery(videoId));
  const { data: video } = useQuery(studioVideoQuery(videoId));

  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  const title = video ? t.studio.subtitles.ofVideo(video.title) : t.studio.subtitles.title;
  return (
    <main className="page page-wide">
      <title>{pageTitle(title)}</title>
      <VideoHead videoId={videoId} title={video?.title ?? t.common.video} hasStats />
      {isPending && <p role="status">{t.studio.subtitles.loading}</p>}
      <div role="alert">
        {error && !subtitles && <p className="form-error">{errorMessage(error)(t)}</p>}
      </div>
      {subtitles?.status === 'missing' && (
        <EmptyState icon="subtitles">{t.studio.subtitles.missing}</EmptyState>
      )}
      {subtitles && subtitles.status !== 'missing' && subtitles.lines.length === 0 && (
        <EmptyState icon="subtitles">{t.studio.subtitles.noSpeech}</EmptyState>
      )}
      {subtitles && subtitles.lines.length > 0 && (
        <Editor key={videoId} videoId={videoId} subtitles={subtitles} />
      )}
    </main>
  );
}

type EditorProps = { videoId: string; subtitles: Subtitles };

function Editor({ videoId, subtitles }: EditorProps) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const form = useRef<HTMLFormElement>(null);
  const player = useRef<HTMLVideoElement>(null);
  // Only what is not saved, so a new answer of the server does not replace it.
  const [typed, setTyped] = useState<ReadonlyMap<number, string>>(new Map());
  const [refused, setRefused] = useState<ReadonlySet<number>>(new Set());
  const [failure, setFailure] = useText();
  const [saved, setSaved] = useText();
  const { queryKey } = subtitlesQuery(videoId);

  const change = useMutation({
    mutationFn: (lines: { startMs: number; text: string }[]) =>
      unwrap(
        api.PUT('/studio/videos/{videoId}/subtitles', {
          params: { path: { videoId } },
          body: { version: subtitles.version, lines },
        }),
      ),
  });

  const { status, reason, lines } = subtitles;
  const changed = lines.flatMap(({ startMs, text, draftText }) => {
    const next = typed.get(startMs);
    return next === undefined || next === (draftText ?? text) ? [] : [{ startMs, text: next }];
  });

  function showRefused(starts: number[]) {
    setRefused(new Set(starts));
    if (starts.length === 0) return;
    form.current?.querySelector<HTMLElement>(`[name="line-${Math.min(...starts)}"]`)?.focus();
  }

  async function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (change.isPending || changed.length === 0) return;
    setFailure();
    setSaved();
    const long = changed.filter(({ text }) => !fitsScreen(text)).map(({ startMs }) => startMs);
    showRefused(long);
    if (long.length > 0) return;
    try {
      // An older answer about the state must not replace the new one.
      await queryClient.cancelQueries({ queryKey });
      const updated = await change.mutateAsync(changed);
      queryClient.setQueryData(queryKey, updated);
      // What the author has typed during the request stays.
      setTyped(
        (now) =>
          new Map(
            [...now].filter(
              ([start, text]) => !changed.some((l) => l.startMs === start && l.text === text),
            ),
          ),
      );
      setSaved((t) => (updated.status === 'moderation' ? t.studio.subtitles.sent : t.common.saved));
      void queryClient.invalidateQueries({ queryKey: videoQuery(videoId).queryKey });
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) {
        await queryClient.invalidateQueries({ queryKey });
        setFailure((t) => t.studio.subtitles.changed);
        return;
      }
      const fields = error instanceof ApiError ? Object.keys(error.fields) : [];
      const starts = fields
        .filter((name) => name.startsWith('lines.'))
        .map((name) => Number(name.slice(6)));
      showRefused(starts);
      if (starts.length === 0) setFailure(errorMessage(error));
    }
  }

  function jump(startMs: number) {
    const element = player.current;
    if (!element) return;
    element.currentTime = startMs / 1000;
    element.play().catch(() => undefined);
  }

  return (
    <>
      <div className="studio-state">
        <div role="status">
          <Status status={status === 'missing' ? 'moderation' : status}>
            {t.studio.statuses[status === 'missing' ? 'moderation' : status]}
          </Status>
          {reason && <p className="status-reason">{reasonText(t, reason)}</p>}
        </div>
        <Visibility videoId={videoId} isEnabled={subtitles.isEnabled} />
      </div>
      <div className="subtitles">
        <Preview videoId={videoId} element={player} />
        <form ref={form} noValidate onSubmit={(event) => void submit(event)}>
          <p className="field-hint">{t.studio.subtitles.hint}</p>
          <ol className="subtitle-lines">
            {lines.map((line) => (
              <LineField
                key={line.startMs}
                line={line}
                value={typed.get(line.startMs) ?? line.draftText ?? line.text}
                isRefused={refused.has(line.startMs)}
                onChange={(text) => setTyped((now) => new Map(now).set(line.startMs, text))}
                onJump={() => jump(line.startMs)}
              />
            ))}
          </ol>
          <div className="subtitle-save">
            <div role="alert">{failure && <p className="form-error">{failure}</p>}</div>
            <div className="form-actions">
              <button
                type="submit"
                className="button"
                aria-disabled={change.isPending || changed.length === 0}
              >
                {change.isPending ? t.common.wait : t.common.saveChanges}
              </button>
              <span role="status">
                {changed.length > 0 ? t.studio.subtitles.unsaved(changed.length) : saved}
              </span>
            </div>
          </div>
        </form>
      </div>
    </>
  );
}

type LineProps = {
  line: Subtitles['lines'][number];
  value: string;
  isRefused: boolean;
  onChange: (text: string) => void;
  onJump: () => void;
};

function LineField({ line, value, isRefused, onChange, onJump }: LineProps) {
  const t = useMessages();
  const { startMs, text, draftText } = line;
  const time = t.format.duration(startMs);
  const id = `line-${startMs}`;
  let hint: string | undefined;
  if (isRefused) hint = t.studio.subtitles.long(maxRowLength);
  else if (draftText !== null) {
    hint = text ? t.studio.subtitles.nowShown(text) : t.studio.subtitles.nowHidden;
  } else if (!value.trim()) hint = t.studio.subtitles.removed;
  return (
    <li>
      <button
        type="button"
        className="link-button"
        aria-label={t.studio.subtitles.playFrom(time)}
        onClick={onJump}
      >
        {time}
      </button>
      <div className="field">
        <textarea
          name={id}
          rows={2}
          aria-label={t.studio.subtitles.lineAt(time)}
          aria-invalid={isRefused || undefined}
          aria-describedby={hint && `${id}-hint`}
          value={value}
          onChange={({ target }) => onChange(target.value)}
        />
        {hint && (
          <p id={`${id}-hint`} className={isRefused ? 'field-error' : 'field-hint'}>
            {hint}
          </p>
        )}
      </div>
    </li>
  );
}

function Visibility({ videoId, isEnabled }: { videoId: string; isEnabled: boolean }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { queryKey } = subtitlesQuery(videoId);
  const change = useMutation({
    mutationFn: (isEnabled: boolean) =>
      unwrap(
        api.PUT('/studio/videos/{videoId}/subtitles/visibility', {
          params: { path: { videoId } },
          body: { isEnabled },
        }),
      ),
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey }),
        queryClient.invalidateQueries({ queryKey: videoQuery(videoId).queryKey }),
      ]),
  });
  const failure: Text | undefined = change.error ? errorMessage(change.error) : undefined;
  return (
    <div>
      <label className="check">
        <input
          type="checkbox"
          checked={change.isPending ? change.variables : isEnabled}
          onChange={({ target }) => {
            if (!change.isPending) change.mutate(target.checked);
          }}
        />
        {t.studio.subtitles.show}
      </label>
      <div role="alert">{failure && <p className="form-error">{failure(t)}</p>}</div>
    </div>
  );
}

/** A plain player: a visit of the author is not a view. */
function Preview({
  videoId,
  element,
}: {
  videoId: string;
  element: RefObject<HTMLVideoElement | null>;
}) {
  const t = useMessages();
  const [hasFailed, setFailed] = useState(false);
  useEffect(() => {
    if (!element.current) return undefined;
    const source = `/api/v1/videos/${videoId}/hls/master.m3u8`;
    const started = play(element.current, source, 0, ({ failed }) => setFailed(failed));
    return () => {
      started.stop();
    };
  }, [videoId, element]);
  return (
    <div className="subtitle-preview">
      {/* The text stands beside the video. */}
      {/* eslint-disable-next-line jsx-a11y-x/media-has-caption */}
      <video ref={element} controls playsInline aria-label={t.studio.subtitles.video} />
      <div role="alert">{hasFailed && <p className="form-error">{t.watch.playbackFailed}</p>}</div>
    </div>
  );
}
