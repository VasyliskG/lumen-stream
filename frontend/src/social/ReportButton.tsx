import { useId, useRef, useState } from 'react';
import { api, ApiError, unwrap, type ReportInput } from '../api/client.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { SelectField, TextAreaField } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { Icon } from '../ui/Icon.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';
import { useSignInRedirect } from './signIn.ts';

const maxDetailsLength = 500;

type Props = {
  contentType: 'video' | 'comment' | 'post';
  contentId: string;
  className: string;
  /** The label with the name of the object, for screen readers. */
  fullLabel?: string;
};

/** Asks why the content is wrong and sends it to moderators. */
export function ReportButton({ contentType, contentId, className, fullLabel }: Props) {
  const t = useMessages();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const dialog = useRef<HTMLDialogElement>(null);
  const [open, setOpen] = useState(false);
  const [answer, setAnswer] = useText();
  const titleId = useId();

  async function send(body: ReportInput): Promise<FormFailure<ReportInput> | undefined> {
    try {
      const { isNew } = await unwrap(
        api.POST('/reports/{contentType}/{contentId}', {
          params: { path: { contentType, contentId } },
          body,
        }),
      );
      setAnswer((t) => (isNew ? t.social.reportSent : t.social.alreadyReported));
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof ApiError && error.status === 404) {
        return { message: (t) => t.social.reportGone };
      }
      return { message: errorMessage(error) };
    }
  }

  return (
    <div>
      <button
        type="button"
        className={className}
        aria-label={fullLabel}
        onClick={() => {
          if (!user) return goToSignIn();
          setAnswer();
          setOpen(true);
          dialog.current?.showModal();
        }}
      >
        {contentType !== 'comment' && <Icon name="report" />}
        <span className="toggle-label">{t.social.report}</span>
      </button>
      <dialog
        ref={dialog}
        className="dialog"
        aria-labelledby={titleId}
        onClose={() => setOpen(false)}
      >
        <h2 id={titleId}>{t.social.reportTitles[contentType]}</h2>
        <div role="status">{answer && <p>{answer}</p>}</div>
        {open && !answer && (
          <Form<ReportInput>
            submitLabel={t.social.sendReport}
            read={(data) => ({
              // The empty option does not pass the validation.
              reason: String(data.get('reason') ?? '') as ReportInput['reason'],
              details: String(data.get('details') ?? '').trim(),
            })}
            validate={({ reason, details = '' }) =>
              onlyErrors({
                reason: reason ? undefined : (t) => t.social.reportReasonRequired,
                details:
                  characters(details) > maxDetailsLength
                    ? (t) => t.social.reportDetailsLong(maxDetailsLength)
                    : undefined,
              })
            }
            onSubmit={send}
          >
            {(errors) => (
              <>
                <SelectField
                  label={t.social.reportReason}
                  name="reason"
                  defaultValue=""
                  error={errors.reason}
                >
                  <option value="">{t.social.chooseReason}</option>
                  {Object.entries(t.social.reportReasons).map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </SelectField>
                <TextAreaField
                  label={t.social.reportDetails}
                  name="details"
                  rows={3}
                  hint={t.social.reportHint}
                  error={errors.details}
                />
              </>
            )}
          </Form>
        )}
        <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
          {t.social.closeReport}
        </button>
      </dialog>
    </div>
  );
}
