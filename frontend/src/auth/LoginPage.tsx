import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useLocation, useNavigate } from 'react-router';
import { api, ApiError, unwrap, type Credentials } from '../api/client.ts';
import { authSettingsQuery, startSession } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import type { FormFailure } from '../ui/Form.tsx';
import { AuthForm } from './AuthForm.tsx';
import { nextPath } from './guards.ts';
import { validateCredentials } from './validation.ts';

export function LoginPage() {
  const t = useMessages();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { search } = useLocation();
  const { data: settings } = useQuery(authSettingsQuery);

  async function login(body: Credentials): Promise<FormFailure<Credentials> | undefined> {
    try {
      const user = await unwrap(api.POST('/auth/login', { body }));
      startSession(queryClient, user);
      await navigate(nextPath(search), { replace: true });
      return undefined;
    } catch (error) {
      return { message: loginError(error) };
    }
  }

  return (
    <AuthForm<Credentials>
      title={t.auth.signInTitle}
      submitLabel={t.common.signIn}
      read={(data) => ({
        email: String(data.get('email')).trim(),
        password: String(data.get('password')),
      })}
      validate={validateCredentials}
      onSubmit={login}
      actions={settings?.canResetPassword && <Link to="/forgot-password">{t.account.forgot}</Link>}
      footer={t.auth.noAccount((text) => (
        <Link to={`/register${search}`}>{text}</Link>
      ))}
    >
      {(errors) => (
        <>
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
            autoComplete="current-password"
            error={errors.password}
          />
        </>
      )}
    </AuthForm>
  );
}

function loginError(error: unknown): Text {
  if (error instanceof ApiError) {
    if (error.status === 401) return (t) => t.auth.wrongCredentials;
    if (error.status === 403) return (t) => t.auth.blocked;
  }
  return errorMessage(error);
}
