import { ApiError, type PostInput } from '../api/client.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

// The limits repeat the API contract, the server checks them again.
const maxBody = 2000;
const maxOption = 100;
export const minOptions = 2;
export const maxOptions = 5;
const postsPerDay = 10;

export function validatePost({ body, options }: PostInput, isPoll: boolean) {
  const errors: FieldErrors<PostInput> = {
    body: !body
      ? (t) => t.community.bodyRequired
      : characters(body) > maxBody
        ? (t) => t.community.bodyLong(maxBody)
        : undefined,
  };
  if (isPoll) {
    errors.options =
      options.length < minOptions
        ? (t) => t.community.optionsFew(minOptions)
        : new Set(options).size < options.length
          ? (t) => t.community.optionsSame
          : options.some((option) => characters(option) > maxOption)
            ? (t) => t.community.optionLong(maxOption)
            : undefined;
  }
  return onlyErrors(errors);
}

export function postFailure(error: unknown, isNew: boolean): FormFailure<PostInput> {
  if (error instanceof ApiError) {
    if (error.status === 429 && isNew) {
      const hours = Math.ceil((error.retryAfterSeconds ?? 3600) / 3600);
      return { message: (t) => t.community.dayLimit(postsPerDay, hours) };
    }
    if (error.code === 'email_not_confirmed') {
      return { message: (t) => t.account.notConfirmed };
    }
    if (error.code === 'image_not_uploaded') return { message: (t) => t.community.imageGone };
    if (error.code === 'poll_published') return { message: (t) => t.community.pollPublished };
    if (error.status === 400 && error.fields.body) {
      return { fields: { body: (t) => t.community.bodyRefused } };
    }
    if (error.status === 400 && error.fields.videoId) {
      return { message: (t) => t.community.videoGone };
    }
    if (error.status === 404 && !isNew) return { message: (t) => t.community.postGone };
  }
  return { message: errorMessage(error) };
}
