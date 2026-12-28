import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { clientsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { Cell, DataTable } from '../ui/DataTable.tsx';
import { DialogButton } from '../ui/DialogButton.tsx';
import { Form } from '../ui/Form.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { useAccessErrors } from './access.ts';
import { AdminTabs } from './AdminTabs.tsx';
import { ClientFormFields } from './ClientFormFields.tsx';
import {
  clientError,
  clientFailure,
  readClient,
  useClients,
  validateClient,
  type ClientFields,
} from './clients.ts';
import { LoadError } from './LoadError.tsx';

/** Applications that use the moderation service. */
export function ClientsPage() {
  const t = useMessages();
  const { data: clients, error, isPending } = useQuery(clientsQuery);
  const [message, setMessage] = useText();

  return (
    <>
      <title>{pageTitle(t.admin.clients)}</title>
      <PageHead
        title={t.admin.clients}
        actions={
          clients && (
            <DialogButton label={t.admin.addClient} title={t.admin.newClient} className="button">
              {(close) => (
                <AddClient
                  onDone={(text) => {
                    setMessage(text);
                    close();
                  }}
                  onCancel={close}
                />
              )}
            </DialogButton>
          )
        }
        tabs={<AdminTabs />}
      />
      <p className="lead">{t.admin.clientsLead}</p>
      {isPending && <p role="status">{t.admin.loadingClients}</p>}
      <LoadError error={error} describe={clientError} />
      <p role="status" className="queue-notice">
        {message}
      </p>
      {clients?.length === 0 && <p>{t.admin.noClients}</p>}
      {clients && clients.length > 0 && (
        <DataTable
          label={t.admin.clients}
          columns={[t.admin.clientName, t.admin.limit, t.admin.state]}
        >
          {clients.map((client) => (
            <tr key={client.id} className={client.isActive ? undefined : 'row-off'}>
              <Cell column={t.admin.clientName} isMain>
                <Link to={`/admin/clients/${client.id}`}>{client.name}</Link>
              </Cell>
              <Cell column={t.admin.limit}>{t.format.number(client.requestsPerMinute)}</Cell>
              <Cell column={t.admin.state}>
                {client.isActive ? t.admin.clientOn : t.admin.clientOff}
              </Cell>
            </tr>
          ))}
        </DataTable>
      )}
    </>
  );
}

type AddClientProps = { onDone: (message: Text) => void; onCancel: () => void };

function AddClient({ onDone, onCancel }: AddClientProps) {
  const t = useMessages();
  const { create } = useClients();
  const recover = useAccessErrors();
  return (
    <Form<ClientFields>
      submitLabel={t.admin.add}
      actions={
        <button type="button" className="link-button" onClick={onCancel}>
          {t.common.cancel}
        </button>
      }
      read={readClient}
      validate={validateClient}
      onSubmit={async ({ name, requestsPerMinute }) => {
        try {
          await create({ name, requestsPerMinute: Number(requestsPerMinute), isActive: true });
        } catch (error) {
          return recover(error) ? undefined : clientFailure(error);
        }
        onDone((t) => t.admin.clientAdded(name));
        return undefined;
      }}
    >
      {(errors) => <ClientFormFields errors={errors} />}
    </Form>
  );
}
