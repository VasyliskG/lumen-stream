import { useMessages } from '../i18n/context.ts';
import { Tabs } from '../ui/Tabs.tsx';

/** Links between the pages of moderators. */
export function ModerationNav() {
  const t = useMessages();
  return (
    <Tabs
      label={t.moderation.sections}
      tabs={[
        { to: '/moderation', text: t.moderation.queue, end: true },
        { to: '/moderation/rules', text: t.moderation.rulesAndThresholds },
      ]}
    />
  );
}
