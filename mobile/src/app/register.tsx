import { useRouter } from 'expo-router';
import { useState } from 'react';
import { ApiError, hasStatus, type Registration } from '../api/client.ts';
import { useMessages, type Text } from '../i18n/messages.ts';
import { register, signIn } from '../session/signIn.ts';
import {
  hasErrors,
  passwordLength,
  validateRegistration,
  type FieldErrors,
} from '../session/validation.ts';
import { Button } from '../ui/Button.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { FormPage } from '../ui/FormPage.tsx';
import { Txt } from '../ui/Txt.tsx';

/** What the server says about the fields. */
function refusedFields(error: unknown): FieldErrors<Registration> {
  if (hasStatus(error, 409)) return { email: (t) => t.auth.emailTaken };
  if (!(error instanceof ApiError) || error.status !== 400) return {};
  return {
    displayName: error.fields.displayName ? (t) => t.auth.nameRefused : undefined,
    email: error.fields.email ? (t) => t.auth.emailRefused : undefined,
    password: error.fields.password ? (t) => t.auth.passwordRefused : undefined,
  };
}

export default function RegisterScreen() {
  const t = useMessages();
  const router = useRouter();
  const [form, setForm] = useState<Registration>({ displayName: '', email: '', password: '' });
  const [errors, setErrors] = useState<FieldErrors<Registration>>({});
  const [failure, setFailure] = useState<{ text: Text }>();
  const [isSending, setSending] = useState(false);

  async function submit() {
    if (isSending) return;
    const filled = { ...form, displayName: form.displayName.trim(), email: form.email.trim() };
    const wrong = validateRegistration(filled);
    setErrors(wrong);
    setFailure(undefined);
    if (hasErrors(wrong)) return;
    setSending(true);
    try {
      await register(filled);
    } catch (error) {
      const refused = refusedFields(error);
      setErrors(refused);
      if (!hasErrors(refused)) setFailure({ text: errorMessage(error) });
      setSending(false);
      return;
    }
    try {
      await signIn(filled);
      if (router.canGoBack()) router.back();
      else router.replace('/');
    } catch {
      // The account exists now, so registering again would only say that it is taken.
      router.replace({ pathname: '/login', params: { email: filled.email } });
    }
  }

  return (
    <FormPage>
      <Field
        label={t.auth.name}
        hint={t.auth.nameHint}
        error={errors.displayName}
        value={form.displayName}
        onChangeText={(displayName) => setForm({ ...form, displayName })}
        autoComplete="name"
      />
      <Field
        label={t.auth.email}
        error={errors.email}
        value={form.email}
        onChangeText={(email) => setForm({ ...form, email })}
        autoComplete="email"
        inputMode="email"
        autoCapitalize="none"
      />
      <Field
        label={t.auth.password}
        hint={t.auth.passwordHint(passwordLength.min)}
        error={errors.password}
        isPassword
        value={form.password}
        onChangeText={(password) => setForm({ ...form, password })}
        onSubmitEditing={() => void submit()}
        autoComplete="new-password"
        autoCapitalize="none"
      />
      {failure && (
        <Txt tone="error" accessibilityLiveRegion="polite">
          {failure.text(t)}
        </Txt>
      )}
      <Button
        label={isSending ? t.common.wait : t.common.createAccount}
        isDisabled={isSending}
        onPress={() => void submit()}
      />
      <Button isQuiet label={t.common.signIn} onPress={() => router.replace('/login')} />
    </FormPage>
  );
}
