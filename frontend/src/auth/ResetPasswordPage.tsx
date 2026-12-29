import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import type { FormFailure } from '../ui/Form.tsx';
import { AuthForm } from './AuthForm.tsx';
import { useLinkKey } from './linkKey.ts';
import { Stage } from './Stage.tsx';
import { passwordLength, validateNewPassword } from './validation.ts';

type NewPassword = { newPassword: string };

/** The page of the link from a letter about a forgotten password. */
export function ResetPasswordPage() {
  const t = useMessages();
  const key = useLinkKey();
  const queryClient = useQueryClient();
  const [goneKey, setGoneKey] = useState('');
  const [isDone, setDone] = useState(false);

  async function save({ newPassword }: NewPassword): Promise<FormFailure<NewPassword> | undefined> {
    try {
      await unwrap(api.PUT('/auth/password-reset', { body: { key, password: newPassword } }));
      setDone(true);
      // The session of this browser may have ended too.
      await queryClient.resetQueries();
      return undefined;
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 400) return { fields: { newPassword: (t) => t.auth.passwordRefused } };
        if (error.status === 404) {
          setGoneKey(key);
          return undefined;
        }
      }
      return { message: errorMessage(error) };
    }
  }

  if (isDone) {
    return (
      <Stage key="done" title={t.account.passwordSetTitle}>
        <p className="lead">{t.account.passwordSetLead}</p>
        <div className="actions">
          <Link to="/login" className="button">
            {t.common.signIn}
          </Link>
        </div>
      </Stage>
    );
  }
  if (!key || key === goneKey) {
    return (
      <Stage key="gone" title={t.account.linkGoneTitle}>
        <p className="lead">{t.account.resetLinkGone}</p>
        <div className="actions">
          <Link to="/forgot-password" className="button">
            {t.account.askNewLink}
          </Link>
        </div>
      </Stage>
    );
  }
  return (
    <AuthForm<NewPassword>
      title={t.account.newPasswordTitle}
      submitLabel={t.account.setPassword}
      read={(data) => ({ newPassword: String(data.get('newPassword')) })}
      validate={validateNewPassword}
      onSubmit={save}
      footer={t.account.allSessionsEnd}
    >
      {(errors) => (
        <Field
          label={t.account.newPassword}
          name="newPassword"
          type="password"
          autoComplete="new-password"
          hint={t.auth.passwordHint(passwordLength.min)}
          error={errors.newPassword}
        />
      )}
    </AuthForm>
  );
}
