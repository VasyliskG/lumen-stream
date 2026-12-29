import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef } from 'react';
import { api, ApiError, unwrap } from '../api/client.ts';
import { sessionsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';

/** Where the user is signed in. The current session ends with the sign-out button. */
export function Sessions() {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const sessions = useQuery(sessionsQuery);
  const list = useRef<HTMLUListElement>(null);
  const [notice, setNotice] = useText();

  const end = useMutation({
    mutationFn: async (sessionId: string) => {
      try {
        await unwrap(api.DELETE('/me/sessions/{sessionId}', { params: { path: { sessionId } } }));
      } catch (error) {
        // It has ended already, for example in another tab.
        if (!(error instanceof ApiError && error.status === 404)) throw error;
      }
    },
    onMutate: () => setNotice(),
    onSuccess: async () => {
      await queryClient.invalidateQueries(sessionsQuery);
      setNotice((t) => t.account.ended);
      // The button has disappeared together with its row.
      list.current?.focus({ preventScroll: true });
    },
    onError: (error) => {
      recover401(error);
    },
  });

  async function endOthers(): Promise<Text | null | undefined> {
    setNotice();
    try {
      await unwrap(api.DELETE('/me/sessions'));
    } catch (error) {
      return recover401(error) ? null : errorMessage(error);
    }
    await queryClient.invalidateQueries(sessionsQuery);
    setNotice((t) => t.account.othersEnded);
    return undefined;
  }

  const error = sessions.error ?? end.error;
  return (
    <>
      <p>{t.account.sessionsLead}</p>
      {sessions.isPending && <p role="status">{t.account.loadingSessions}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      <ul ref={list} className="sessions" tabIndex={-1}>
        {sessions.data?.map(({ id, deviceName, createdAt, lastActiveAt, isCurrent }) => {
          const device = deviceName ?? t.account.unknownDevice;
          return (
            <li key={id} className="session">
              <div>
                <p className="session-device">{device}</p>
                <p className="session-facts">
                  <span>
                    {isCurrent
                      ? t.account.thisSession
                      : t.account.activeAgo(t.format.ago(lastActiveAt))}
                  </span>
                  <span>{t.account.signedInAt(t.format.dateTime(createdAt))}</span>
                </p>
              </div>
              {!isCurrent && (
                <button
                  type="button"
                  className="link-button danger"
                  aria-label={t.account.endOn(device)}
                  disabled={end.isPending}
                  onClick={() => end.mutate(id)}
                >
                  {t.account.end}
                </button>
              )}
            </li>
          );
        })}
      </ul>
      <p role="status">{notice}</p>
      {sessions.data?.some(({ isCurrent }) => !isCurrent) && (
        <ConfirmButton
          label={t.account.endOthers}
          question={t.account.endOthersQuestion}
          text={t.account.endOthersText}
          isDanger
          onConfirm={endOthers}
          onDone={() => list.current?.focus({ preventScroll: true })}
        />
      )}
    </>
  );
}
