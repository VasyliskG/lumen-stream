import { useRouter } from 'expo-router';
import { useMessages } from '../i18n/messages.ts';
import { Button } from '../ui/Button.tsx';
import { Empty } from '../ui/States.tsx';
import { useSession } from './session.ts';

/** Stands in place of what only a signed-in user has. */
export function SignInPrompt({ text }: { text: string }) {
  const t = useMessages();
  const router = useRouter();
  const { hasEnded } = useSession();
  return (
    <Empty text={hasEnded ? t.common.sessionExpired : text}>
      <Button label={t.common.signIn} onPress={() => router.push('/login')} />
      <Button isQuiet label={t.common.createAccount} onPress={() => router.push('/register')} />
    </Empty>
  );
}
