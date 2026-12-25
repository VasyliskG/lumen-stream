import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router';
import { clientsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { Form } from '../ui/Form.tsx';
import { pageTitle } from '../ui/title.ts';
import { useAccessErrors } from './access.ts';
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
      <h1>{t.admin.clients}</h1>
      <p className="lead">{t.admin.clientsLead}</p>
      {isPending && <p role="status">{t.admin.loadingClients}</p>}
      <LoadError error={error} describe={clientError} />
      {clients && <AddClient onDone={setMessage} />}
      <p role="status" className="queue-notice">
        {message}
      </p>
      {clients?.length === 0 && <p>{t.admin.noClients}</p>}
      <ul className="rules" aria-label={t.admin.clients}>
        {clients?.map((client) => (
          <li key={client.id} className={`rule${client.isActive ? '' : ' rule-off'}`}>
            <p className="rule-value">
              <Link to={`/admin/clients/${client.id}`}>{client.name}</Link>
            </p>
            <p className="playlist-facts">
              {t.admin.clientFacts(client.requestsPerMinute, client.isActive)}
            </p>
          </li>
        ))}
      </ul>
    </>
  );
}

function AddClient({ onDone }: { onDone: (message: Text) => void }) {
  const t = useMessages();
  const { create } = useClients();
  const recover = useAccessErrors();
  const [added, setAdded] = useState(0);
  return (
    <Form<ClientFields>
      // The form is empty again after a client is added.
      key={added}
      submitLabel={t.admin.addClient}
      read={readClient}
      validate={validateClient}
      onSubmit={async ({ name, requestsPerMinute }) => {
        try {
          await create({ name, requestsPerMinute: Number(requestsPerMinute), isActive: true });
        } catch (error) {
          return recover(error) ? undefined : clientFailure(error);
        }
        onDone((t) => t.admin.clientAdded(name));
        setAdded((n) => n + 1);
        return undefined;
      }}
    >
      {(errors) => <ClientFormFields errors={errors} />}
    </Form>
  );
}
