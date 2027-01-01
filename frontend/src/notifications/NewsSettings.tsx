import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, unwrap } from '../api/client.ts';
import { notificationSettingsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';

/** What the user wants to be told about. Every change is saved at once. */
export function NewsSettings() {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const { data, error } = useQuery(notificationSettingsQuery);
  const save = useMutation({
    mutationFn: (newPosts: boolean) =>
      unwrap(api.PUT('/notifications/settings', { body: { newPosts } })),
    onSuccess: (_data, newPosts) =>
      queryClient.setQueryData(notificationSettingsQuery.queryKey, { newPosts }),
    onError: (error) => {
      recover401(error);
    },
  });
  const failure = error ?? save.error;

  return (
    <>
      <label className="check">
        <input
          type="checkbox"
          checked={save.isPending ? save.variables : Boolean(data?.newPosts)}
          disabled={!data}
          onChange={({ target }) => {
            if (!save.isPending) save.mutate(target.checked);
          }}
        />
        <span>{t.notifications.aboutPosts}</span>
      </label>
      <p className="field-hint">{t.notifications.aboutPostsHint}</p>
      <div role="alert">{failure && <p className="form-error">{errorMessage(failure)(t)}</p>}</div>
    </>
  );
}
