import { useQueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type StudioVideo } from '../api/client.ts';
import { studioKey, studioVideoQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { uploads } from './uploads.ts';

type Props = {
  video: StudioVideo;
  label: string;
  /** The label with the title of the video, for screen readers. */
  fullLabel?: string;
  /** Runs before the lists forget the video, so its page can be left. */
  onDone: () => void | Promise<void>;
};

export function DeleteVideo({ video, label, fullLabel, onDone }: Props) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const { id, title } = video;

  async function remove() {
    try {
      await unwrap(api.DELETE('/studio/videos/{videoId}', { params: { path: { videoId: id } } }));
    } catch (error) {
      if (recover401(error)) return null;
      // Already deleted in another tab.
      if (!(error instanceof ApiError && error.status === 404)) return errorMessage(error);
    }
    uploads.cancel(id);
    return undefined;
  }

  async function forget() {
    await onDone();
    queryClient.removeQueries({ queryKey: studioVideoQuery(id).queryKey });
    await queryClient.invalidateQueries({ queryKey: studioKey });
  }

  return (
    <ConfirmButton
      label={label}
      fullLabel={fullLabel}
      confirmLabel={t.common.delete}
      question={t.studio.deleteQuestion(title)}
      text={t.studio.deleteText}
      isDanger
      onConfirm={remove}
      onDone={() => void forget()}
    />
  );
}
