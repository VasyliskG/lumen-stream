import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { api, ApiError, unwrap, type AppealInput, type ContentType } from '../api/client.ts';
import { rejectionQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { TextAreaField } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { reasonText } from '../ui/reasonText.ts';
import { characters, onlyErrors } from '../ui/validate.ts';
import { useSignInRedirect } from './signIn.ts';

const maxAppealLength = 1000;

type Props = {
  contentType: ContentType;
  contentId: string;
  /** For pages that do not show the reason of the rejection themselves. */
  withReason?: boolean;
};

/** Lets the author disagree with a rejection. Shown only for rejected content. */
export function AppealBox({ contentType, contentId, withReason = false }: Props) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const query = rejectionQuery(contentType, contentId);
  const { data, error } = useQuery(query);
  const [writing, setWriting] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  async function send(body: AppealInput): Promise<FormFailure<AppealInput> | undefined> {
    try {
      const created = await unwrap(
        api.POST('/rejections/{contentType}/{contentId}/appeal', {
          params: { path: { contentType, contentId } },
          body,
        }),
      );
      queryClient.setQueryData(query.queryKey, created);
      setWriting(false);
      // The form disappears, so the focus goes to what has replaced it.
      box.current?.focus();
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof ApiError && (error.status === 409 || error.status === 404)) {
        void queryClient.invalidateQueries({ queryKey: query.queryKey });
        return { message: (t) => t.social.appealRefused };
      }
      return { message: errorMessage(error) };
    }
  }

  // 404 means that the content is not rejected any more, and the page learns it soon.
  if (error && !(error instanceof ApiError && error.status === 404)) {
    return (
      <div role="alert">
        <p className="form-error">{errorMessage(error)(t)}</p>
      </div>
    );
  }
  if (error || !data) return null;
  const { reason, appeal } = data;

  return (
    <div ref={box} className="appeal" tabIndex={-1}>
      {withReason && <p>{t.social.rejectedBecause(reasonText(t, reason))}</p>}
      {appeal ? (
        <>
          <p role="status">{t.social.appealStatuses[appeal.status]}</p>
          <p className="appeal-text">{t.social.yourAppeal(appeal.text)}</p>
          {appeal.answer && (
            <p className="appeal-text">{t.social.appealAnswer(reasonText(t, appeal.answer))}</p>
          )}
        </>
      ) : writing ? (
        <Form<AppealInput>
          submitLabel={t.social.sendAppeal}
          read={(data) => ({ text: String(data.get('text') ?? '').trim() })}
          validate={({ text }) =>
            onlyErrors({
              text: !text
                ? (t) => t.social.appealRequired
                : characters(text) > maxAppealLength
                  ? (t) => t.social.appealLong(maxAppealLength)
                  : undefined,
            })
          }
          onSubmit={send}
          actions={
            <button type="button" className="link-button" onClick={() => setWriting(false)}>
              {t.common.cancel}
            </button>
          }
        >
          {(errors) => (
            <TextAreaField
              label={t.social.appealLabel}
              name="text"
              rows={3}
              // The author has just asked for this form.
              // eslint-disable-next-line jsx-a11y-x/no-autofocus
              autoFocus
              hint={t.social.appealHint}
              error={errors.text}
            />
          )}
        </Form>
      ) : (
        <button type="button" className="link-button" onClick={() => setWriting(true)}>
          {t.social.appeal}
        </button>
      )}
    </div>
  );
}
