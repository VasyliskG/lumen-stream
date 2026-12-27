import type { Credentials, Registration } from '../api/client.ts';
import type { Text } from '../i18n/messages.ts';

export type FieldErrors<Form> = Partial<Record<keyof Form, Text>>;

// The limits repeat the API contract, the server checks them again.
export const passwordLength = { min: 10, max: 128 };
const nameLength = { min: 2, max: 50 };
const maxEmailLength = 254;
const maxCommentLength = 2000;

/** The number of characters as people see them: an emoji counts as one. */
const characters = (value: string) => [...value].length;

function checkEmail(email: string): Text | undefined {
  if (!email) return (t) => t.auth.emailRequired;
  if (!/^[^\s@]+@[^\s@]+$/.test(email) || email.length > maxEmailLength) {
    return (t) => t.auth.emailWrong;
  }
  return undefined;
}

export function validateCredentials(form: Credentials): FieldErrors<Credentials> {
  return {
    email: checkEmail(form.email),
    password: form.password ? undefined : (t) => t.auth.passwordRequired,
  };
}

export function validateRegistration(form: Registration): FieldErrors<Registration> {
  const name = characters(form.displayName);
  const password = characters(form.password);
  const errors: FieldErrors<Registration> = { email: checkEmail(form.email) };
  if (name < nameLength.min || name > nameLength.max) {
    errors.displayName = (t) => t.auth.nameLength(nameLength.min, nameLength.max);
  }
  if (password < passwordLength.min) {
    errors.password = (t) => t.auth.passwordShort(passwordLength.min);
  } else if (password > passwordLength.max) {
    errors.password = (t) => t.auth.passwordLong(passwordLength.max);
  }
  return errors;
}

export function validateComment(body: string): Text | undefined {
  if (!body) return (t) => t.social.commentRequired;
  if (characters(body) > maxCommentLength) return (t) => t.social.commentLong(maxCommentLength);
  return undefined;
}

export const hasErrors = (errors: object) => Object.values(errors).some(Boolean);
