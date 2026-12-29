import { ApiError, type CommentInput } from '../api/client.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

const maxCommentLength = 2000;

export function readComment(data: FormData): CommentInput {
  return { body: String(data.get('body') ?? '').trim() };
}

export function validateComment({ body }: CommentInput): FieldErrors<CommentInput> {
  return onlyErrors({
    body: !body
      ? (t) => t.social.commentRequired
      : characters(body) > maxCommentLength
        ? (t) => t.social.commentLong(maxCommentLength)
        : undefined,
  });
}

export function commentFailure(error: unknown): FormFailure<CommentInput> {
  if (error instanceof ApiError && error.status === 400 && error.fields.body) {
    return { fields: { body: (t) => t.social.commentRefused } };
  }
  if (error instanceof ApiError && error.code === 'email_not_confirmed') {
    return { message: (t) => t.account.notConfirmed };
  }
  return { message: errorMessage(error) };
}
