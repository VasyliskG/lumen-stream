import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type Playlist, type PlaylistInput } from '../api/client.ts';
import { playlistQuery, playlistsKey, playlistsQuery } from '../api/queries.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { PlaylistForm } from './PlaylistForm.tsx';
import { playlistFacts } from './playlistInput.ts';

/** Playlists of the signed-in user. */
export function PlaylistsPage() {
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
      <title>Плейлисти — lumen-stream</title>
      <h1>Плейлисти</h1>
      <PlaylistForm key={formKey} submitLabel="Створити плейлист" onSave={create} />
      {isPending && <p role="status">Завантажуємо плейлисти…</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)}</p>}</div>
      {playlists?.length === 0 && <p className="lead">У вас ще немає плейлистів.</p>}
      <ul className="playlists">
        {playlists?.map((playlist) => (
          <PlaylistRow key={playlist.id} playlist={playlist} />
        ))}
      </ul>
    </main>
  );
}

function PlaylistRow({ playlist }: { playlist: Playlist }) {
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
      <p className="playlist-facts">{playlistFacts(playlist)}</p>
      {editing ? (
        <PlaylistForm
          submitLabel="Зберегти"
          playlist={playlist}
          onSave={save}
          actions={
            <button type="button" className="link-button" onClick={() => setEditing(false)}>
              Скасувати
            </button>
          }
        />
      ) : (
        <div className="playlist-actions">
          <button
            type="button"
            className="link-button"
            aria-label={`Змінити «${playlist.title}»`}
            onClick={() => setEditing(true)}
          >
            Змінити
          </button>
          <DeletePlaylist playlist={playlist} />
        </div>
      )}
    </li>
  );
}

function DeletePlaylist({ playlist }: { playlist: Playlist }) {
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
        aria-label={`Видалити «${playlist.title}»`}
        onClick={() => dialog.current?.showModal()}
      >
        Видалити
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby={titleId}>
        <h2 id={titleId}>Видалити «{playlist.title}»?</h2>
        <p>Самі відео залишаться, а плейлист повернути не можна.</p>
        <div role="alert">
          {remove.error && <p className="form-error">{errorMessage(remove.error)}</p>}
        </div>
        <div className="form-actions">
          <button
            type="button"
            className="button button-danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            Видалити
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            Залишити
          </button>
        </div>
      </dialog>
    </>
  );
}
