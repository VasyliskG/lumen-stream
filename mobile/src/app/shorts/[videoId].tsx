import { useLocalSearchParams, useRouter } from 'expo-router';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { ShortsFeed } from '../../shorts/ShortsFeed.tsx';

/** A short video from a list, and the feed after it. */
export default function ShortScreen() {
  const { videoId } = useLocalSearchParams<{ videoId: string }>();
  const { bottom } = useSafeAreaInsets();
  const router = useRouter();
  return <ShortsFeed start={videoId} bottomInset={bottom} onBack={() => router.back()} />;
}
