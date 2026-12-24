import { useQueryClient } from '@tanstack/react-query';
import { Link, useLocation, useNavigate } from 'react-router';
import { api, ApiError, unwrap, type Registration } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { AuthForm } from './AuthForm.tsx';
import { passwordLength, validateRegistration } from './validation.ts';

export function RegisterPage() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { search } = useLocation();

  async function register(body: Registration): Promise<FormFailure<Registration> | undefined> {
    try {
      const user = await unwrap(api.POST('/auth/register', { body }));
      queryClient.setQueryData(meQuery.queryKey, user);
      await navigate(`/welcome${search}`, { replace: true });
      return undefined;
    } catch (error) {
      return registerError(error);
    }
  }

  return (
    <AuthForm<Registration>
      title="Новий акаунт"
      submitLabel="Створити акаунт"
      read={(data) => ({
        displayName: String(data.get('displayName')).trim(),
        email: String(data.get('email')).trim(),
        password: String(data.get('password')),
      })}
      validate={validateRegistration}
      onSubmit={register}
      footer={
        <>
          Уже маєте акаунт? <Link to={`/login${search}`}>Увійдіть</Link>
        </>
      }
    >
      {(errors) => (
        <>
          <Field
            label="Ім’я"
            name="displayName"
            autoComplete="nickname"
            hint="Його бачитимуть інші під вашими коментарями"
            error={errors.displayName}
          />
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
            autoComplete="new-password"
            hint={`Щонайменше ${passwordLength.min} символів`}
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
      return { fields: { email: 'Акаунт із цією поштою вже існує. Увійдіть у нього.' } };
    }
    if (error.status === 400) {
      const fields: FieldErrors<Registration> = {};
      if (error.fields.displayName) fields.displayName = 'Це ім’я не підходить, введіть інше';
      if (error.fields.email) fields.email = 'Перевірте адресу електронної пошти';
      if (error.fields.password) fields.password = 'Цей пароль не підходить, введіть інший';
      if (Object.keys(fields).length > 0) return { fields };
    }
  }
  return { message: errorMessage(error) };
}
