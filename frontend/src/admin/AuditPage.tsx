import { useInfiniteQuery } from '@tanstack/react-query';
import type { AuditEntry } from '../api/client.ts';
import { auditQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { Cell, DataTable } from '../ui/DataTable.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { AdminTabs } from './AdminTabs.tsx';
import { actionText, actorName, describeDetails } from './audit.ts';
import { LoadError } from './LoadError.tsx';

/** What administrators and moderators have done, the newest first. */
export function AuditPage() {
  const t = useMessages();
  const audit = useInfiniteQuery(auditQuery);
  const items = audit.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <>
      <title>{pageTitle(t.admin.audit)}</title>
      <PageHead title={t.admin.audit} tabs={<AdminTabs />} />
      <p className="lead">{t.admin.auditLead}</p>
      {audit.isPending && <p role="status">{t.admin.loadingAudit}</p>}
      <LoadError error={audit.error} />
      {audit.data && items.length === 0 && <p>{t.admin.noAudit}</p>}
      {items.length > 0 && (
        <DataTable
          label={t.admin.audit}
          columns={[t.admin.what, t.admin.details, t.admin.who, t.admin.when]}
        >
          {items.map((entry) => (
            <Entry key={entry.id} entry={entry} />
          ))}
        </DataTable>
      )}
      {audit.hasNextPage && (
        <button
          type="button"
          className="button admin-more"
          disabled={audit.isFetchingNextPage}
          onClick={() => void audit.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </>
  );
}

function Entry({ entry }: { entry: AuditEntry }) {
  const t = useMessages();
  const facts = describeDetails(t, entry);
  return (
    <tr>
      <Cell column={t.admin.what} isMain>
        {actionText(t, entry)}
      </Cell>
      <Cell column={t.admin.details}>
        {facts.length > 0 && (
          <dl className="audit-facts">
            {facts.map(({ label, text }) => (
              <div key={label}>
                <dt>{t.admin.fact(label)}</dt>
                <dd>{text}</dd>
              </div>
            ))}
          </dl>
        )}
      </Cell>
      <Cell column={t.admin.who}>{actorName(t, entry)}</Cell>
      <Cell column={t.admin.when}>
        <time dateTime={entry.createdAt}>{t.format.dateTime(entry.createdAt)}</time>
      </Cell>
    </tr>
  );
}
