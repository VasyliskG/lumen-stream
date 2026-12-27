import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import { api, ApiError, unwrap, type Playlist, type PlaylistInput } from '../api/client.ts';
import { playlistQuery, playlistsKey, playlistsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon } from '../ui/Icon.tsx';
import { PlaylistForm } from './PlaylistForm.tsx';
import { playlistFacts } from './playlistInput.ts';

/** Opens the list of own playlists with marks for this video. */
export function AddToPlaylist({ videoId }: { videoId: string }) {
  const t = useMessages();
  const { user, goToSignIn } = useSignInRedirect();
  const dialog = useRef<HTMLDialogElement>(null);
  const [open, setOpen] = useState(false);
  const titleId = useId();

  return (
    <div className="toggle-box">
      <button
        type="button"
        className="toggle"
        onClick={() => {
          if (!user) return goToSignIn();
          setOpen(true);
          dialog.current?.showModal();
        }}
      >
        <Icon name="playlists" />
        <span className="toggle-label">{t.playlists.add}</span>
      </button>
      <dialog
        ref={dialog}
        className="dialog"
        aria-labelledby={titleId}
        onClose={() => setOpen(false)}
      >
        <h2 id={titleId}>{t.playlists.add}</h2>
        {open && <Choice videoId={videoId} />}
        <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
          {t.playlists.close}
        </button>
      </dialog>
    </div>
  );
}

function Choice({ videoId }: { videoId: string }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { data: playlists, error, isPending } = useQuery(playlistsQuery(videoId));
  const [formKey, setFormKey] = useState(0);
  const [notAdded, setNotAdded] = useText();

  async function create(body: PlaylistInput) {
    setNotAdded();
    const { id: playlistId } = await unwrap(api.POST('/playlists', { body }));
    try {
      await putVideo(playlistId, videoId, true);
    } catch {
      // The playlist exists already, so another try of the form would make a copy.
      setNotAdded((t) => t.playlists.notAdded(body.title));
    }
    setFormKey((n) => n + 1);
    await queryClient.invalidateQueries({ queryKey: playlistsKey });
  }

  return (
    <>
      {isPending && <p role="status">{t.playlists.loadingAll}</p>}
      <div role="alert">
        {error && <p className="form-error">{errorMessage(error)(t)}</p>}
        {notAdded && <p className="form-error">{notAdded}</p>}
      </div>
      {playlists && playlists.length > 0 && (
        <ul className="playlist-choice">
          {playlists.map((playlist) => (
            <PlaylistMark key={playlist.id} playlist={playlist} videoId={videoId} />
          ))}
        </ul>
      )}
      <PlaylistForm key={formKey} submitLabel={t.playlists.createAndAdd} onSave={create} />
    </>
  );
}

function PlaylistMark({ playlist, videoId }: { playlist: Playlist; videoId: string }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const { queryKey } = playlistsQuery(videoId);
  const mark = useMutation({
    mutationFn: (contains: boolean) => putVideo(playlist.id, videoId, contains),
    onSuccess: (_data, contains) => {
      queryClient.setQueryData(queryKey, (old) =>
        old?.map((p) => (p.id === playlist.id ? { ...p, containsVideo: contains } : p)),
      );
      void queryClient.invalidateQueries({ queryKey: playlistQuery(playlist.id).queryKey });
    },
    onError: (error) => {
      recover401(error);
    },
    // The counters come from the server. After a failure the playlist may be gone.
    onSettled: () => void queryClient.invalidateQueries({ queryKey: playlistsKey }),
  });

  return (
    <li>
      <label className="check">
        <input
          type="checkbox"
          checked={mark.isPending ? mark.variables : Boolean(playlist.containsVideo)}
          onChange={({ target }) => {
            if (!mark.isPending) mark.mutate(target.checked);
          }}
        />
        <span className="playlist-name">
          {playlist.title}
          <span className="playlist-facts">{playlistFacts(t, playlist)}</span>
        </span>
      </label>
      <div role="alert">
        {mark.error && <p className="form-error">{markError(mark.error)(t)}</p>}
      </div>
    </li>
  );
}

function putVideo(playlistId: string, videoId: string, contains: boolean) {
  const params = { path: { playlistId, videoId } };
  return unwrap(
    contains
      ? api.PUT('/playlists/{playlistId}/videos/{videoId}', { params })
      : api.DELETE('/playlists/{playlistId}/videos/{videoId}', { params }),
  );
}

function markError(error: unknown): Text {
  if (error instanceof ApiError && error.status === 409) {
    return (t) => t.playlists.full;
  }
  return errorMessage(error);
}
