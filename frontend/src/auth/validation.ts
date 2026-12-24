import type { Credentials, Registration } from '../api/client.ts';
import type { FieldErrors } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

// The limits repeat the API contract, the server checks them again.
export const passwordLength = { min: 10, max: 128 };
const nameLength = { min: 2, max: 50 };
const maxEmailLength = 254;

function checkEmail(email: string): string | undefined {
  if (!email) return 'Введіть електронну пошту';
  if (!/^[^\s@]+@[^\s@]+$/.test(email) || email.length > maxEmailLength) {
    return 'Перевірте адресу: вона має виглядати як name@example.com';
  }
  return undefined;
}

export function validateRegistration(form: Registration): FieldErrors<Registration> {
  const name = characters(form.displayName);
  const password = characters(form.password);
  return onlyErrors({
    displayName:
      name < nameLength.min || name > nameLength.max
        ? `Ім’я має містити від ${nameLength.min} до ${nameLength.max} символів`
        : undefined,
    email: checkEmail(form.email),
    password:
      password < passwordLength.min
        ? `Пароль закороткий: потрібно щонайменше ${passwordLength.min} символів`
        : password > passwordLength.max
          ? `Пароль задовгий: щонайбільше ${passwordLength.max} символів`
          : undefined,
  });
}

export function validateCredentials(form: Credentials): FieldErrors<Credentials> {
  return onlyErrors({
    email: checkEmail(form.email),
    password: form.password ? undefined : 'Введіть пароль',
  });
}
