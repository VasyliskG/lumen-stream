import { ApiError, type Playlist, type PlaylistInput } from '../api/client.ts';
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
      ? 'Вкажіть назву'
      : characters(title) > maxTitleLength
        ? `Назва має бути не довша за ${maxTitleLength} символів`
        : undefined,
  });
}

export function playlistFailure(error: unknown): FormFailure<PlaylistInput> {
  if (error instanceof ApiError) {
    if (error.status === 400 && error.fields.title) {
      return { fields: { title: 'Ця назва не підходить, перевірте довжину й символи' } };
    }
    if (error.status === 409) {
      return {
        message: 'У вас уже 200 плейлистів. Видаліть непотрібний, щоб створити новий.',
      };
    }
  }
  return { message: errorMessage(error) };
}

/** "Публічний · 5 відео". */
export function playlistFacts({ isPublic, itemCount }: Playlist): string {
  return `${isPublic ? 'Публічний' : 'Приватний'} · ${itemCount} відео`;
}
