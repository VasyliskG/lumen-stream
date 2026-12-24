import { useQueryClient } from '@tanstack/react-query';
import { Link, useLocation, useNavigate } from 'react-router';
import { api, ApiError, unwrap, type Credentials } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import type { FormFailure } from '../ui/Form.tsx';
import { AuthForm } from './AuthForm.tsx';
import { nextPath } from './guards.ts';
import { validateCredentials } from './validation.ts';

export function LoginPage() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { search } = useLocation();

  async function login(body: Credentials): Promise<FormFailure<Credentials> | undefined> {
    try {
      const user = await unwrap(api.POST('/auth/login', { body }));
      queryClient.setQueryData(meQuery.queryKey, user);
      await navigate(nextPath(search), { replace: true });
      return undefined;
    } catch (error) {
      return { message: loginError(error) };
    }
  }

  return (
    <AuthForm<Credentials>
      title="Вхід"
      submitLabel="Увійти"
      read={(data) => ({
        email: String(data.get('email')).trim(),
        password: String(data.get('password')),
      })}
      validate={validateCredentials}
      onSubmit={login}
      footer={
        <>
          Ще немає акаунта? <Link to={`/register${search}`}>Створіть його</Link>
        </>
      }
    >
      {(errors) => (
        <>
          <Field
            label="Електронна пошта"
            name="email"
            type="email"
            autoComplete="username"
            error={errors.email}
          />
          <Field
            label="Пароль"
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

function loginError(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 401) return 'Неправильна пошта або пароль.';
    if (error.status === 403) return 'Цей акаунт заблоковано адміністратором.';
  }
  return errorMessage(error);
}
