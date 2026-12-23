import type { Credentials, Registration } from '../api/client.ts';

// The limits repeat the API contract, the server checks them again.
export const passwordLength = { min: 10, max: 128 };
const nameLength = { min: 2, max: 50 };
const maxEmailLength = 254;

export type FieldErrors<T> = Partial<Record<keyof T, string>>;

// People see characters, not UTF-16 units, so an emoji counts as one.
const length = (value: string) => [...value].length;

function checkEmail(email: string): string | undefined {
  if (!email) return 'Введіть електронну пошту';
  if (!/^[^\s@]+@[^\s@]+$/.test(email) || email.length > maxEmailLength) {
    return 'Перевірте адресу: вона має виглядати як name@example.com';
  }
  return undefined;
}

function clean<T extends object>(errors: T): T {
  return Object.fromEntries(Object.entries(errors).filter(([, message]) => message)) as T;
}

export function validateRegistration(form: Registration): FieldErrors<Registration> {
  const name = length(form.displayName);
  const password = length(form.password);
  return clean({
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
  return clean({
    email: checkEmail(form.email),
    password: form.password ? undefined : 'Введіть пароль',
  });
}
