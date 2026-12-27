import { useQueryClient } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { api, hasStatus, unwrap } from '../api/client.ts';
import { commentsQuery } from '../api/queries.ts';
import { useMessages, type Text } from '../i18n/messages.ts';
import { useSession } from '../session/session.ts';
import { validateComment } from '../session/validation.ts';
import { Button } from '../ui/Button.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { space } from '../ui/theme.ts';

export function CommentForm({ videoId }: { videoId: string }) {
  const t = useMessages();
  const router = useRouter();
  const queryClient = useQueryClient();
  const { token } = useSession();
  const [input, setInput] = useState('');
  const [error, setError] = useState<{ text: Text }>();
  const [isSending, setSending] = useState(false);

  async function send() {
    const body = input.trim();
    const wrong = validateComment(body);
    if (wrong) return setError({ text: wrong });
    setError(undefined);
    setSending(true);
    try {
      const created = await unwrap(
        api.POST('/videos/{videoId}/comments', { params: { path: { videoId } }, body: { body } }),
      );
      setInput('');
      const { queryKey } = commentsQuery(videoId);
      queryClient.setQueryData(queryKey, (old) => {
        const [first, ...rest] = old?.pages ?? [];
        if (!old || !first) return old;
        const others = first.items.filter(({ id }) => id !== created.id);
        return { ...old, pages: [{ ...first, items: [created, ...others] }, ...rest] };
      });
    } catch (error) {
      if (hasStatus(error, 401)) router.push('/login');
      setError({
        text: hasStatus(error, 400) ? (t) => t.social.commentRefused : errorMessage(error),
      });
    } finally {
      setSending(false);
    }
  }

  return (
    <View style={styles.form}>
      {token ? (
        <>
          <Field
            label={t.social.yourComment}
            error={error?.text}
            value={input}
            onChangeText={setInput}
            multiline
          />
          <Button
            label={isSending ? t.common.wait : t.social.send}
            isDisabled={isSending}
            onPress={() => void send()}
          />
        </>
      ) : (
        <Button isQuiet label={t.social.writeComment} onPress={() => router.push('/login')} />
      )}
    </View>
  );
}

const styles = StyleSheet.create({ form: { gap: space.s, paddingHorizontal: space.m } });
