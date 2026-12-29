import { useState } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import type { FormFailure } from '../ui/Form.tsx';
import { AuthForm } from './AuthForm.tsx';
import { Stage } from './Stage.tsx';
import { validateEmail } from './validation.ts';

type Request = { email: string };

export function ForgotPasswordPage() {
  const t = useMessages();
  const [sentTo, setSentTo] = useState('');
  const toSignIn = <Link to="/login">{t.account.toSignIn}</Link>;

  async function ask(body: Request): Promise<FormFailure<Request> | undefined> {
    try {
      await unwrap(api.POST('/auth/password-reset', { body }));
      setSentTo(body.email);
      return undefined;
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 400) return { fields: { email: (t) => t.auth.emailRefused } };
        if (error.status === 404) return { message: (t) => t.account.noReset };
      }
      return { message: errorMessage(error) };
    }
  }

  if (sentTo) {
    return (
      <Stage key="sent" title={t.account.linkSentTitle}>
        <p className="lead" role="status">
          {t.account.linkSent(sentTo)}
        </p>
        <p className="sheet-footer">{toSignIn}</p>
      </Stage>
    );
  }
  return (
    <AuthForm<Request>
      title={t.account.forgotTitle}
      submitLabel={t.account.sendLink}
      read={(data) => ({ email: String(data.get('email')).trim() })}
      validate={validateEmail}
      onSubmit={ask}
      footer={toSignIn}
    >
      {(errors) => (
        <>
          <p>{t.account.forgotLead}</p>
          <Field
            label={t.auth.email}
            name="email"
            type="email"
            autoComplete="username"
            error={errors.email}
          />
        </>
      )}
    </AuthForm>
  );
}
