import { useQueryClient } from '@tanstack/react-query';
import { Link, useLocation, useNavigate } from 'react-router';
import { api, ApiError, unwrap, type Registration } from '../api/client.ts';
import { startSession } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { AuthForm } from './AuthForm.tsx';
import { passwordLength, validateRegistration } from './validation.ts';

export function RegisterPage() {
  const t = useMessages();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { search } = useLocation();

  async function register(body: Registration): Promise<FormFailure<Registration> | undefined> {
    try {
      const user = await unwrap(api.POST('/auth/register', { body }));
      startSession(queryClient, user);
      await navigate(`/welcome${search}`, { replace: true });
      return undefined;
    } catch (error) {
      return registerError(error);
    }
  }

  return (
    <AuthForm<Registration>
      title={t.auth.registerTitle}
      submitLabel={t.common.createAccount}
      read={(data) => ({
        displayName: String(data.get('displayName')).trim(),
        email: String(data.get('email')).trim(),
        password: String(data.get('password')),
      })}
      validate={validateRegistration}
      onSubmit={register}
      footer={t.auth.hasAccount((text) => (
        <Link to={`/login${search}`}>{text}</Link>
      ))}
    >
      {(errors) => (
        <>
          <Field
            label={t.auth.name}
            name="displayName"
            autoComplete="nickname"
            hint={t.auth.nameHint}
            error={errors.displayName}
          />
          <Field
            label={t.auth.email}
            name="email"
            type="email"
            autoComplete="username"
            error={errors.email}
          />
          <Field
            label={t.auth.password}
            name="password"
            type="password"
            autoComplete="new-password"
            hint={t.auth.passwordHint(passwordLength.min)}
            error={errors.password}
          />
        </>
      )}
    </AuthForm>
  );
}

function registerError(error: unknown): FormFailure<Registration> {
  if (error instanceof ApiError) {
    if (error.status === 409) {
      return { fields: { email: (t) => t.auth.emailTaken } };
    }
    if (error.status === 400) {
      const fields: FieldErrors<Registration> = {};
      if (error.fields.displayName) fields.displayName = (t) => t.auth.nameRefused;
      if (error.fields.email) fields.email = (t) => t.auth.emailRefused;
      if (error.fields.password) fields.password = (t) => t.auth.passwordRefused;
      if (Object.keys(fields).length > 0) return { fields };
    }
  }
  return { message: errorMessage(error) };
}
