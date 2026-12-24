import { ApiError, type Playlist, type PlaylistInput } from '../api/client.ts';
import type { Messages } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

const maxTitleLength = 100;

export function readPlaylist(data: FormData): PlaylistInput {
  return {
    title: String(data.get('title') ?? '').trim(),
    isPublic: data.get('isPublic') !== null,
  };
}

export function validatePlaylist({ title }: PlaylistInput): FieldErrors<PlaylistInput> {
  return onlyErrors({
    title: !title
      ? (t) => t.playlists.titleRequired
      : characters(title) > maxTitleLength
        ? (t) => t.playlists.titleLong(maxTitleLength)
        : undefined,
  });
}

export function playlistFailure(error: unknown): FormFailure<PlaylistInput> {
  if (error instanceof ApiError) {
    if (error.status === 400 && error.fields.title) {
      return { fields: { title: (t) => t.playlists.titleRefused } };
    }
    if (error.status === 409) {
      return { message: (t) => t.playlists.tooMany };
    }
  }
  return { message: errorMessage(error) };
}

/** "Public · 5 videos". */
export function playlistFacts(t: Messages, { isPublic, itemCount }: Playlist): string {
  return t.playlists.facts(isPublic, itemCount);
}
