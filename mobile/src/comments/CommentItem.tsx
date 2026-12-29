import { StyleSheet, View } from 'react-native';
import type { Comment } from '../api/client.ts';
import { useMessages } from '../i18n/messages.ts';
import { Txt } from '../ui/Txt.tsx';
import { space } from '../ui/theme.ts';

export function CommentItem({ comment }: { comment: Comment }) {
  const t = useMessages();
  const { author, body, createdAt, status, isDeleted } = comment;
  if (isDeleted) {
    return (
      <View accessible style={styles.comment}>
        <Txt tone="muted">{t.social.commentDeleted}</Txt>
      </View>
    );
  }
  return (
    <View accessible style={styles.comment}>
      <Txt kind="small" tone="muted">
        {author.displayName} · {t.format.ago(createdAt)}
      </Txt>
      {/* Only the author gets comments that are not published. */}
      {status !== 'published' && (
        <Txt kind="small" tone={status === 'rejected' ? 'error' : 'muted'}>
          {status === 'rejected' ? t.social.rejected : t.social.inReview}
        </Txt>
      )}
      <Txt>{body}</Txt>
    </View>
  );
}

const styles = StyleSheet.create({ comment: { paddingHorizontal: space.m, gap: space.xs } });
