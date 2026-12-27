import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useParams } from 'react-router';
import type { Client } from '../api/client.ts';
import { clientKeysQuery, clientsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { Form } from '../ui/Form.tsx';
import { pageTitle } from '../ui/title.ts';
import { useAccessErrors } from './access.ts';
import { ClientFormFields } from './ClientFormFields.tsx';
import {
  ClientChanged,
  clientError,
  clientFailure,
  readClient,
  useClients,
  validateClient,
  type ClientFields,
} from './clients.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { Keys } from './Keys.tsx';
import { LoadError } from './LoadError.tsx';

/** One client of the moderation service with its keys. */
export function ClientPage() {
  const t = useMessages();
  const { clientId = '' } = useParams();
  const { data: clients, error, isPending } = useQuery(clientsQuery);
  const client = clients?.find(({ id }) => id === clientId);
  const title = client?.name ?? t.admin.clients;

  return (
    <>
      <title>{pageTitle(title)}</title>
      <p className="admin-back">
        <Link to="/admin/clients">{t.admin.allClients}</Link>
      </p>
      <h1 className="admin-text">{title}</h1>
      {isPending && <p role="status">{t.admin.loadingClients}</p>}
      <LoadError error={error} describe={clientError} />
      {clients && !client && <p className="lead">{t.admin.clientGone}</p>}
      {client && (
        <>
          <p className="playlist-facts">
            {t.admin.clientFacts(client.requestsPerMinute, client.isActive)}
          </p>
          {/* Another client must not get the full key or the texts of this one. */}
          <Keys key={`keys-${client.id}`} clientId={client.id} />
          <Settings key={`settings-${client.id}`} client={client} />
        </>
      )}
    </>
  );
}

function Settings({ client }: { client: Client }) {
  const t = useMessages();
  const { update } = useClients();
  const recover = useAccessErrors();
  const [message, setMessage] = useText();
  // What the administrator has last seen. The query may load newer values in the
  // background, and they must not pass for the seen ones.
  const [seen, setSeen] = useState(client);

  return (
    <section className="settings-section" aria-labelledby="client-settings">
      <h2 id="client-settings">{t.admin.settings}</h2>
      <Form<ClientFields>
        submitLabel={t.common.saveChanges}
        read={readClient}
        validate={validateClient}
        onSubmit={async ({ name, requestsPerMinute }) => {
          setMessage();
          const input = { name, requestsPerMinute: Number(requestsPerMinute) };
          try {
            setSeen(await update(seen, input));
          } catch (error) {
            if (recover(error)) return undefined;
            if (!(error instanceof ClientChanged)) return clientFailure(error);
            const { current } = error;
            setSeen(current);
            return { message: changedText(current) };
          }
          setMessage((t) => t.admin.clientSaved);
          return undefined;
        }}
      >
        {(errors) => <ClientFormFields client={client} errors={errors} />}
      </Form>
      <p role="status" className="queue-notice">
        {message}
      </p>
      <Activity
        client={client}
        onDone={(text, updated) => {
          setSeen(updated);
          setMessage(text);
        }}
      />
    </section>
  );
}

const changedText =
  (current: Client): Text =>
  (t) =>
    t.admin.clientChanged(
      current.name,
      t.admin.clientFacts(current.requestsPerMinute, current.isActive),
    );

type ActivityProps = { client: Client; onDone: (message: Text, updated: Client) => void };

/** Switches the client on and off. */
function Activity({ client, onDone }: ActivityProps) {
  const t = useMessages();
  const { data: keys } = useQuery(clientKeysQuery(client.id));
  const { update } = useClients();
  const recover = useAccessErrors();
  const { name, isActive } = client;

  if (!keys) return null; // it is not known yet whether this is the own client
  if (isActive && keys.some(({ isOwn }) => isOwn)) return <p>{t.admin.ownClient}</p>;
  return (
    <ConfirmButton
      label={isActive ? t.admin.disable : t.admin.enable}
      question={isActive ? t.admin.disableQuestion(name) : t.admin.enableQuestion(name)}
      text={isActive ? t.admin.disableText : t.admin.enableText}
      isDanger={isActive}
      onConfirm={async () => {
        try {
          const updated = await update(client, { isActive: !isActive });
          onDone((t) => (isActive ? t.admin.clientDisabled : t.admin.clientEnabled), updated);
        } catch (error) {
          if (recover(error)) return null;
          return error instanceof ClientChanged ? changedText(error.current) : clientError(error);
        }
        return undefined;
      }}
    />
  );
}
