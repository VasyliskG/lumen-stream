import { useMessages } from '../i18n/context.ts';
import { Tabs } from '../ui/Tabs.tsx';

export function StudioTabs() {
  const t = useMessages();
  return (
    <Tabs
      label={t.common.workSections.studio}
      tabs={[
        { to: '/studio', text: t.studio.myVideos, end: true },
        { to: '/studio/stats', text: t.studio.stats.title },
        { to: '/studio/channel', text: t.studio.channel },
      ]}
    />
  );
}
