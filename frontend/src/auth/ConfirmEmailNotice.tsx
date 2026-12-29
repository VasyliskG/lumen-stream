import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';

/** Tells why something is closed until the email is confirmed. */
export function ConfirmEmailNotice({ reason }: { reason?: string }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  // The link opens in another tab. After the return this notice must go away.
  const { data: user } = useQuery({ ...meQuery, refetchOnWindowFocus: 'always' });
  const send = useMutation({
    mutationFn: () => unwrap(api.POST('/me/email-confirmation')),
    onSettled: () => queryClient.invalidateQueries(meQuery),
  });
  if (!user?.mustConfirmEmail) return null;

  return (
    <div className="confirm-email">
      {reason && <p className="confirm-email-reason">{reason}</p>}
      <p>{t.account.confirmLetter(user.email)}</p>
      <button
        type="button"
        className="button button-quiet"
        disabled={send.isPending}
        onClick={() => send.mutate()}
      >
        {t.account.sendAgain}
      </button>
      <p role="status">{send.isSuccess && t.account.sentAgain}</p>
      <div role="alert">
        {send.error && <p className="form-error">{errorMessage(send.error)(t)}</p>}
      </div>
    </div>
  );
}
