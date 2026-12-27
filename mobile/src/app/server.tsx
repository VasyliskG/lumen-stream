import { useRouter } from 'expo-router';
import { ServerForm } from '../session/ServerForm.tsx';

export default function ServerScreen() {
  const router = useRouter();
  return <ServerForm onDone={() => router.dismissTo('/')} />;
}
