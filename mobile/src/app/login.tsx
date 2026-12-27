import { useLocalSearchParams, useRouter } from 'expo-router';
import { useRef, useState, type ComponentRef } from 'react';
import type { TextInput } from 'react-native';
import { hasStatus } from '../api/client.ts';
import { useMessages, type Text } from '../i18n/messages.ts';
import { signIn } from '../session/signIn.ts';
import { useSession } from '../session/session.ts';
import { hasErrors, validateCredentials } from '../session/validation.ts';
import { Button } from '../ui/Button.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { FormPage } from '../ui/FormPage.tsx';
import { Txt } from '../ui/Txt.tsx';

function loginError(error: unknown): Text {
  if (hasStatus(error, 401)) return (t) => t.auth.wrongCredentials;
  if (hasStatus(error, 403)) return (t) => t.auth.blocked;
  return errorMessage(error);
}

export default function LoginScreen() {
  const t = useMessages();
  const router = useRouter();
  const { hasEnded } = useSession();
  // After the registration, if only the second step has failed.
  const params = useLocalSearchParams<{ email?: string }>();
  const [form, setForm] = useState({ email: params.email ?? '', password: '' });
  const [errors, setErrors] = useState<ReturnType<typeof validateCredentials>>({});
  const [failure, setFailure] = useState<{ text: Text }>();
  const [isSending, setSending] = useState(false);
  const password = useRef<ComponentRef<typeof TextInput>>(null);

  async function submit() {
    if (isSending) return;
    const filled = { ...form, email: form.email.trim() };
    const wrong = validateCredentials(filled);
    setErrors(wrong);
    setFailure(undefined);
    if (hasErrors(wrong)) return;
    setSending(true);
    try {
      await signIn(filled);
      if (router.canGoBack()) router.back();
      else router.replace('/');
    } catch (error) {
      setFailure({ text: loginError(error) });
    } finally {
      setSending(false);
    }
  }

  return (
    <FormPage>
      {hasEnded && <Txt>{t.common.sessionExpired}</Txt>}
      {params.email && <Txt>{t.mobile.accountCreated}</Txt>}
      <Field
        testID="email"
        label={t.auth.email}
        error={errors.email}
        value={form.email}
        onChangeText={(email) => setForm({ ...form, email })}
        onSubmitEditing={() => password.current?.focus()}
        submitBehavior="submit"
        returnKeyType="next"
        autoComplete="email"
        inputMode="email"
        autoCapitalize="none"
      />
      <Field
        ref={password}
        testID="password"
        label={t.auth.password}
        error={errors.password}
        isPassword
        value={form.password}
        onChangeText={(value) => setForm({ ...form, password: value })}
        onSubmitEditing={() => void submit()}
        autoComplete="current-password"
        autoCapitalize="none"
      />
      {failure && (
        <Txt tone="error" accessibilityLiveRegion="polite">
          {failure.text(t)}
        </Txt>
      )}
      <Button
        label={isSending ? t.common.wait : t.common.signIn}
        isDisabled={isSending}
        onPress={() => void submit()}
      />
      <Button isQuiet label={t.common.createAccount} onPress={() => router.replace('/register')} />
    </FormPage>
  );
}
