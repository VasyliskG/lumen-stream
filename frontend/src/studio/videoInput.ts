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
    if (title) fields.title = (t) => t.studio.titleRefused;
    if (description) fields.description = (t) => t.studio.descriptionRefused;
    if (categoryId) fields.categoryId = (t) => t.studio.categoryRefused;
    if (tags) fields.tags = (t) => t.studio.tagsRefused;
    if (Object.keys(fields).length > 0) return { fields };
  }
  if (error instanceof ApiError && error.code === 'email_not_confirmed') {
    return { message: (t) => t.account.notConfirmed };
  }
  return { message: errorMessage(error) };
}
