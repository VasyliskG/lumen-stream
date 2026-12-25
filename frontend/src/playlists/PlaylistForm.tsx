import type { ReactNode } from 'react';
import type { Playlist, PlaylistInput } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { Field } from '../ui/Field.tsx';
import { Form } from '../ui/Form.tsx';
import { playlistFailure, readPlaylist, validatePlaylist } from './playlistInput.ts';

type PlaylistFormProps = {
  submitLabel: string;
  /** The playlist to change; a new one has no values yet. */
  playlist?: Playlist;
  /** Throws when the server refuses. */
  onSave: (input: PlaylistInput) => Promise<void>;
  actions?: ReactNode;
};

export function PlaylistForm({ submitLabel, playlist, onSave, actions }: PlaylistFormProps) {
  const t = useMessages();
  const { recover401 } = useSignInRedirect();

  return (
    <Form<PlaylistInput>
      submitLabel={submitLabel}
      read={readPlaylist}
      validate={validatePlaylist}
      onSubmit={async (input) => {
        try {
          await onSave(input);
          return undefined;
        } catch (error) {
          return recover401(error) ? undefined : playlistFailure(error);
        }
      }}
      actions={actions}
    >
      {(errors) => (
        <>
          <Field
            label={t.playlists.title}
            name="title"
            autoComplete="off"
            defaultValue={playlist?.title}
            error={errors.title}
          />
          <label className="check">
            <input type="checkbox" name="isPublic" defaultChecked={playlist?.isPublic} />
            <span>{t.playlists.isPublic}</span>
          </label>
        </>
      )}
    </Form>
  );
}
