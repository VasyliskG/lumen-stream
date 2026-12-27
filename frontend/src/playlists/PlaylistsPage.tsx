import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type Playlist, type PlaylistInput } from '../api/client.ts';
import { playlistQuery, playlistsKey, playlistsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { AppealBox } from '../social/AppealBox.tsx';
import { useSignInRedirect } from '../social/signIn.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { DialogButton } from '../ui/DialogButton.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { NameStatus } from '../ui/NameStatus.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { focusTitle, pageTitle } from '../ui/title.ts';
import { PlaylistCover } from './PlaylistCover.tsx';
import { PlaylistForm } from './PlaylistForm.tsx';
import { playlistFacts } from './playlistInput.ts';

/** Playlists of the signed-in user. */
export function PlaylistsPage() {
  const t = useMessages();
  const { data: playlists, error, isPending } = useQuery(playlistsQuery());

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.common.playlists)}</title>
      <PageHead title={t.common.playlists} actions={<CreatePlaylist />} />
      {isPending && <p role="status">{t.playlists.loadingAll}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {playlists?.length === 0 && <EmptyState icon="playlists">{t.playlists.none}</EmptyState>}
      <ul className="cards">
        {playlists?.map((playlist) => (
          <PlaylistCard key={playlist.id} playlist={playlist} />
        ))}
      </ul>
    </main>
  );
}

function CreatePlaylist() {
  const t = useMessages();
  const queryClient = useQueryClient();
  return (
    <DialogButton label={t.playlists.create} title={t.playlists.new} className="button">
      {(close) => (
        <PlaylistForm
          submitLabel={t.playlists.createShort}
          onSave={async (body) => {
            await unwrap(api.POST('/playlists', { body }));
            close();
            await queryClient.invalidateQueries({ queryKey: playlistsKey });
          }}
          actions={
            <button type="button" className="link-button" onClick={close}>
              {t.common.cancel}
            </button>
          }
        />
      )}
    </DialogButton>
  );
}

function PlaylistCard({ playlist }: { playlist: Playlist }) {
  const t = useMessages();
  return (
    <li className="card playlist">
      <PlaylistCover playlist={playlist} />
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
      <div className="playlist-actions">
        <EditPlaylist playlist={playlist} />
        <DeletePlaylist playlist={playlist} />
      </div>
    </li>
  );
}

function EditPlaylist({ playlist }: { playlist: Playlist }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const params = { path: { playlistId: playlist.id } };
  const name = t.playlists.editOne(playlist.title);

  async function save(body: PlaylistInput) {
    await unwrap(api.PUT('/playlists/{playlistId}', { params, body }));
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: playlistsKey }),
      queryClient.invalidateQueries({ queryKey: playlistQuery(playlist.id).queryKey }),
    ]);
  }

  return (
    <DialogButton label={t.common.edit} fullLabel={name} title={name}>
      {(close) => (
        <PlaylistForm
          submitLabel={t.common.save}
          playlist={playlist}
          onSave={async (body) => {
            await save(body);
            close();
          }}
          actions={
            <button type="button" className="link-button" onClick={close}>
              {t.common.cancel}
            </button>
          }
        />
      )}
    </DialogButton>
  );
}

function DeletePlaylist({ playlist }: { playlist: Playlist }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();

  async function remove() {
    try {
      const params = { path: { playlistId: playlist.id } };
      await unwrap(api.DELETE('/playlists/{playlistId}', { params }));
    } catch (error) {
      if (recover401(error)) return null;
      // Already deleted in another tab.
      if (!(error instanceof ApiError && error.status === 404)) return errorMessage(error);
    }
    return undefined;
  }

  async function forget() {
    focusTitle();
    // A list that is still loading could bring the playlist back.
    await queryClient.cancelQueries({ queryKey: playlistsKey });
    queryClient.setQueryData(playlistsQuery().queryKey, (old) =>
      old?.filter(({ id }) => id !== playlist.id),
    );
    queryClient.removeQueries({ queryKey: playlistQuery(playlist.id).queryKey });
    await queryClient.invalidateQueries({ queryKey: playlistsKey });
  }

  return (
    <ConfirmButton
      label={t.common.delete}
      fullLabel={t.playlists.deleteOne(playlist.title)}
      question={t.playlists.deleteQuestion(playlist.title)}
      text={t.playlists.deleteText}
      isDanger
      onConfirm={remove}
      onDone={() => void forget()}
    />
  );
}
