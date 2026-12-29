import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, ApiError, unwrap, type PasswordChange } from '../api/client.ts';
import { sessionsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { passwordLength, validatePasswordChange } from './validation.ts';

export function PasswordForm({ email }: { email: string }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const [formKey, setFormKey] = useState(0);
  const [notice, setNotice] = useText();

  async function change(body: PasswordChange): Promise<FormFailure<PasswordChange> | undefined> {
    setNotice();
    try {
      await unwrap(api.PUT('/me/password', { body }));
      setFormKey((n) => n + 1);
      setNotice((t) => t.account.changed);
      void queryClient.invalidateQueries(sessionsQuery);
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof ApiError && error.status === 400) {
        return error.fields.currentPassword
          ? { fields: { currentPassword: (t) => t.account.currentWrong } }
          : { fields: { newPassword: (t) => t.auth.passwordRefused } };
      }
      return { message: errorMessage(error) };
    }
  }

  return (
    <>
      <Form<PasswordChange>
        key={formKey}
        submitLabel={t.account.change}
        read={(data) => ({
          currentPassword: String(data.get('currentPassword')),
          newPassword: String(data.get('newPassword')),
        })}
        validate={validatePasswordChange}
        onSubmit={change}
      >
        {(errors) => (
          <>
            {/* Tells a password manager which password to replace. */}
            <input type="text" autoComplete="username" value={email} readOnly hidden />
            <Field
              label={t.account.currentPassword}
              name="currentPassword"
              type="password"
              autoComplete="current-password"
              error={errors.currentPassword}
            />
            <Field
              label={t.account.newPassword}
              name="newPassword"
              type="password"
              autoComplete="new-password"
              hint={t.auth.passwordHint(passwordLength.min)}
              error={errors.newPassword}
            />
            <p className="field-hint">{t.account.otherSessionsEnd}</p>
          </>
        )}
      </Form>
      <p role="status">{notice}</p>
    </>
  );
}
