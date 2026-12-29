import type { Credentials, PasswordChange, Registration } from '../api/client.ts';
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

function checkPassword(password: string): Text | undefined {
  const length = characters(password);
  if (length < passwordLength.min) return (t) => t.auth.passwordShort(passwordLength.min);
  if (length > passwordLength.max) return (t) => t.auth.passwordLong(passwordLength.max);
  return undefined;
}

export function validateRegistration(form: Registration): FieldErrors<Registration> {
  const name = characters(form.displayName);
  return onlyErrors({
    displayName:
      name < nameLength.min || name > nameLength.max
        ? (t) => t.auth.nameLength(nameLength.min, nameLength.max)
        : undefined,
    email: checkEmail(form.email),
    password: checkPassword(form.password),
  });
}

export function validateEmail(form: { email: string }): FieldErrors<{ email: string }> {
  return onlyErrors({ email: checkEmail(form.email) });
}

export function validateNewPassword(form: {
  newPassword: string;
}): FieldErrors<{ newPassword: string }> {
  return onlyErrors({ newPassword: checkPassword(form.newPassword) });
}

export function validatePasswordChange(form: PasswordChange): FieldErrors<PasswordChange> {
  return onlyErrors({
    currentPassword: form.currentPassword ? undefined : (t) => t.auth.passwordRequired,
    newPassword: checkPassword(form.newPassword),
  });
}

export function validateCredentials(form: Credentials): FieldErrors<Credentials> {
  return onlyErrors({
    email: checkEmail(form.email),
    password: form.password ? undefined : (t) => t.auth.passwordRequired,
  });
}
