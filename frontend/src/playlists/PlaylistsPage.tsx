import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type Playlist, type PlaylistInput } from '../api/client.ts';
import { playlistQuery, playlistsKey, playlistsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { AppealBox } from '../social/AppealBox.tsx';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { NameStatus } from '../ui/NameStatus.tsx';
import { pageTitle } from '../ui/title.ts';
import { PlaylistForm } from './PlaylistForm.tsx';
import { playlistFacts } from './playlistInput.ts';

/** Playlists of the signed-in user. */
export function PlaylistsPage() {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { data: playlists, error, isPending } = useQuery(playlistsQuery());
  const [formKey, setFormKey] = useState(0);

  async function create(body: PlaylistInput) {
    await unwrap(api.POST('/playlists', { body }));
    setFormKey((n) => n + 1);
    await queryClient.invalidateQueries({ queryKey: playlistsKey });
  }

  return (
    <main className="page">
      <title>{pageTitle(t.common.playlists)}</title>
      <h1>{t.common.playlists}</h1>
      <PlaylistForm key={formKey} submitLabel={t.playlists.create} onSave={create} />
      {isPending && <p role="status">{t.playlists.loadingAll}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {playlists?.length === 0 && <p className="lead">{t.playlists.none}</p>}
      <ul className="playlists">
        {playlists?.map((playlist) => (
          <PlaylistRow key={playlist.id} playlist={playlist} />
        ))}
      </ul>
    </main>
  );
}

function PlaylistRow({ playlist }: { playlist: Playlist }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const { queryKey } = playlistQuery(playlist.id);

  async function save(body: PlaylistInput) {
    await unwrap(
      api.PUT('/playlists/{playlistId}', { params: { path: { playlistId: playlist.id } }, body }),
    );
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: playlistsKey }),
      queryClient.invalidateQueries({ queryKey }),
    ]);
    setEditing(false);
  }

  return (
    <li className="playlist">
      <h2>
        <Link to={`/playlists/${playlist.id}`}>{playlist.title}</Link>
      </h2>
      <p className="playlist-facts">{playlistFacts(t, playlist)}</p>
      <NameStatus
        check={playlist.check}
        note={playlist.isPublic ? t.playlists.hiddenUntilChecked : undefined}
      />
      {playlist.check?.status === 'rejected' && (
        <AppealBox contentType="playlist" contentId={playlist.id} />
      )}
      {editing ? (
        <PlaylistForm
          submitLabel={t.common.save}
          playlist={playlist}
          onSave={save}
          actions={
            <button type="button" className="link-button" onClick={() => setEditing(false)}>
              {t.common.cancel}
            </button>
          }
        />
      ) : (
        <div className="playlist-actions">
          <button
            type="button"
            className="link-button"
            aria-label={t.playlists.editOne(playlist.title)}
            onClick={() => setEditing(true)}
          >
            {t.common.edit}
          </button>
          <DeletePlaylist playlist={playlist} />
        </div>
      )}
    </li>
  );
}

function DeletePlaylist({ playlist }: { playlist: Playlist }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const remove = useMutation({
    mutationFn: async () => {
      try {
        const params = { path: { playlistId: playlist.id } };
        await unwrap(api.DELETE('/playlists/{playlistId}', { params }));
      } catch (error) {
        // Already deleted in another tab.
        if (!(error instanceof ApiError && error.status === 404)) throw error;
      }
    },
    onSuccess: async () => {
      queryClient.removeQueries({ queryKey: playlistQuery(playlist.id).queryKey });
      // A list that is still loading could bring the playlist back.
      await queryClient.cancelQueries({ queryKey: playlistsKey });
      queryClient.setQueryData(playlistsQuery().queryKey, (old) =>
        old?.filter(({ id }) => id !== playlist.id),
      );
      await queryClient.invalidateQueries({ queryKey: playlistsKey });
    },
    onError: (error) => {
      recover401(error);
    },
  });

  return (
    <>
      <button
        type="button"
        className="link-button danger"
        aria-label={t.playlists.deleteOne(playlist.title)}
        onClick={() => dialog.current?.showModal()}
      >
        {t.common.delete}
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby={titleId}>
        <h2 id={titleId}>{t.playlists.deleteQuestion(playlist.title)}</h2>
        <p>{t.playlists.deleteText}</p>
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
