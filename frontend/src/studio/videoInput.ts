import { ApiError, type VideoInput } from '../api/client.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { parseTags } from './validation.ts';

export function readVideo(data: FormData): VideoInput {
  return {
    title: String(data.get('title')).trim(),
    description: String(data.get('description')).trim(),
    categoryId: Number(data.get('categoryId')),
    tags: parseTags(String(data.get('tags'))),
  };
}

export function videoFailure(error: unknown): FormFailure<VideoInput> {
  if (error instanceof ApiError && error.status === 400) {
    const { title, description, categoryId, tags } = error.fields;
    const fields: FieldErrors<VideoInput> = {};
    if (title) fields.title = 'Ця назва не підходить, змініть її';
    if (description) fields.description = 'Цей опис не підходить, змініть його';
    if (categoryId) fields.categoryId = 'Такої категорії вже немає, виберіть іншу';
    if (tags) fields.tags = 'Ці теги не підходять, змініть їх';
    if (Object.keys(fields).length > 0) return { fields };
  }
  return { message: errorMessage(error) };
}
