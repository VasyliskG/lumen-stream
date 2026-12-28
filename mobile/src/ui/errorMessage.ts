import { ApiError } from '../api/client.ts';
import type { Text } from '../i18n/messages.ts';

/** Explains an error that is not tied to a field of a form. */
export function errorMessage(error: unknown): Text {
  if (!(error instanceof ApiError)) return (t) => t.common.offline;
  if (error.status === 429) {
    const minutes = Math.ceil((error.retryAfterSeconds ?? 60) / 60);
    return (t) => t.common.tooManyAttempts(minutes);
  }
  if (error.status === 401) return (t) => t.common.sessionExpired;
  if (error.status >= 500) return (t) => t.common.serverDown;
  return (t) => t.mobile.actionFailed;
}
