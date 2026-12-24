import type { Credentials, Registration } from '../api/client.ts';
import type { Text } from '../i18n/messages.ts';
import type { FieldErrors } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

// The limits repeat the API contract, the server checks them again.
export const passwordLength = { min: 10, max: 128 };
const nameLength = { min: 2, max: 50 };
const maxEmailLength = 254;

function checkEmail(email: string): Text | undefined {
  if (!email) return (t) => t.auth.emailRequired;
  if (!/^[^\s@]+@[^\s@]+$/.test(email) || email.length > maxEmailLength) {
    return (t) => t.auth.emailWrong;
  }
  return undefined;
}

export function validateRegistration(form: Registration): FieldErrors<Registration> {
  const name = characters(form.displayName);
  const password = characters(form.password);
  return onlyErrors({
    displayName:
      name < nameLength.min || name > nameLength.max
        ? (t) => t.auth.nameLength(nameLength.min, nameLength.max)
        : undefined,
    email: checkEmail(form.email),
    password:
      password < passwordLength.min
        ? (t) => t.auth.passwordShort(passwordLength.min)
        : password > passwordLength.max
          ? (t) => t.auth.passwordLong(passwordLength.max)
          : undefined,
  });
}

export function validateCredentials(form: Credentials): FieldErrors<Credentials> {
  return onlyErrors({
    email: checkEmail(form.email),
    password: form.password ? undefined : (t) => t.auth.passwordRequired,
  });
}
