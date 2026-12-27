import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { api, unwrap, type ApiKey, type Scope } from '../api/client.ts';
import { clientKeysQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { Form } from '../ui/Form.tsx';
import { useAccessErrors } from './access.ts';
import { clientError, useClients } from './clients.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { Cell, DataTable } from '../ui/DataTable.tsx';
import { LoadError } from './LoadError.tsx';

const allScopes: Scope[] = ['check', 'review', 'configure', 'admin'];

export function Keys({ clientId }: { clientId: string }) {
  const t = useMessages();
  const { data: keys, error, isPending } = useQuery(clientKeysQuery(clientId));
  // The full key lives only here: not in the cache of requests or in the storage
  // of the browser. It is gone when the page is closed.
  const [secret, setSecret] = useState<string | null>(null);
  const [message, setMessage] = useText();
  const notice = useRef<HTMLParagraphElement>(null);

  return (
    <section className="settings-section" aria-labelledby="client-keys">
      <h2 id="client-keys">{t.admin.keys}</h2>
      {isPending && <p role="status">{t.admin.loadingKeys}</p>}
      <LoadError error={error} describe={clientError} />
      {keys?.length === 0 && <p>{t.admin.noKeys}</p>}
      {keys && keys.length > 0 && (
        <DataTable
          label={t.admin.keys}
          columns={[
            t.admin.fields.prefix,
            t.admin.fields.scopes,
            t.admin.issued,
            t.admin.state,
            t.common.actions,
          ]}
        >
          {keys.map((key) => (
            <KeyRow
              key={key.id}
              clientId={clientId}
              apiKey={key}
              onRevoked={(text) => {
                setMessage(text);
                // The button disappears together with the focus.
                notice.current?.focus();
              }}
            />
          ))}
        </DataTable>
      )}
      <p ref={notice} role="status" tabIndex={-1} className="queue-notice">
        {message}
      </p>
      {secret !== null ? (
        <Secret
          value={secret}
          onHide={() => {
            setSecret(null);
            notice.current?.focus();
          }}
        />
      ) : (
        keys && (
          <NewKey
            clientId={clientId}
            onIssued={(value) => {
              setMessage();
              setSecret(value);
            }}
          />
        )
      )}
    </section>
  );
}

type KeyRowProps = { clientId: string; apiKey: ApiKey; onRevoked: (message: Text) => void };

function KeyRow({ clientId, apiKey, onRevoked }: KeyRowProps) {
  const t = useMessages();
  const { revokeKey } = useClients();
  const recover = useAccessErrors();
  const name = t.admin.keyStart(apiKey.prefix);
  return (
    <tr className={apiKey.revokedAt ? 'row-off' : undefined}>
      <Cell column={t.admin.fields.prefix} isMain>
        {name}
      </Cell>
      <Cell column={t.admin.fields.scopes}>{apiKey.scopes.join(', ')}</Cell>
      <Cell column={t.admin.issued}>{t.format.dateTime(apiKey.createdAt)}</Cell>
      <Cell column={t.admin.state}>
        {apiKey.revokedAt
          ? t.admin.keyRevoked(t.format.dateTime(apiKey.revokedAt))
          : t.admin.keyActive}
      </Cell>
      <Cell column={t.common.actions}>
        {apiKey.isOwn && !apiKey.revokedAt && t.admin.ownKey}
        {!apiKey.isOwn && !apiKey.revokedAt && (
          <ConfirmButton
            label={t.admin.revoke}
            fullLabel={t.admin.revokeKey(name)}
            question={t.admin.revokeQuestion(name)}
            text={t.admin.revokeText}
            isDanger
            onConfirm={async () => {
              try {
                await revokeKey(clientId, apiKey.id);
              } catch (error) {
                return recover(error) ? null : clientError(error);
              }
              return undefined;
            }}
            onDone={() => onRevoked((t) => t.admin.revokedNow(name))}
          />
        )}
      </Cell>
    </tr>
  );
}

type Choice = { scopes: Scope[] };

function NewKey({ clientId, onIssued }: { clientId: string; onIssued: (key: string) => void }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const recover = useAccessErrors();
  return (
    <>
      <h3>{t.admin.newKey}</h3>
      <Form<Choice>
        submitLabel={t.admin.issueKey}
        read={(data) => ({ scopes: allScopes.filter((scope) => data.has(scope)) })}
        validate={(): object => ({})}
        onSubmit={async ({ scopes }) => {
          if (scopes.length === 0) return { message: (t) => t.admin.scopesRequired };
          try {
            // Not a mutation: the query client would remember the answer.
            const { key } = await unwrap(
              api.POST('/admin/moderation-clients/{clientId}/keys', {
                params: { path: { clientId } },
                body: { scopes },
              }),
            );
            onIssued(key);
          } catch (error) {
            return recover(error) ? undefined : { message: clientError(error) };
          } finally {
            // After a failure the service may still have the key, and it must be seen.
            void queryClient.invalidateQueries(clientKeysQuery(clientId));
          }
          return undefined;
        }}
      >
        {() => (
          <fieldset className="scopes">
            <legend>{t.admin.scopes}</legend>
            {allScopes.map((scope) => (
              <label key={scope} className="check">
                <input type="checkbox" name={scope} />
                {t.admin.scopeTexts[scope]}
              </label>
            ))}
          </fieldset>
        )}
      </Form>
    </>
  );
}

function Secret({ value, onHide }: { value: string; onHide: () => void }) {
  const t = useMessages();
  const input = useRef<HTMLInputElement>(null);
  const [message, setMessage] = useText();

  async function copy() {
    setMessage();
    try {
      await navigator.clipboard.writeText(value);
      setMessage((t) => t.admin.copied);
    } catch {
      // Without HTTPS browsers have no clipboard for pages.
      input.current?.select();
      setMessage((t) => t.admin.copyFailed);
    }
  }

  return (
    <div className="secret" role="group" aria-labelledby="secret-title">
      <h3 id="secret-title">{t.admin.secretTitle}</h3>
      <p id="secret-text">{t.admin.secretText}</p>
      <div className="field">
        <label htmlFor="secret">{t.admin.secret}</label>
        <input
          ref={input}
          id="secret"
          readOnly
          value={value}
          autoComplete="off"
          aria-describedby="secret-text"
          // The form with the focus has just been replaced with this text.
          // eslint-disable-next-line jsx-a11y-x/no-autofocus
          autoFocus
        />
      </div>
      <div className="form-actions">
        <button type="button" className="button" onClick={() => void copy()}>
          {t.admin.copy}
        </button>
        <button type="button" className="link-button" onClick={onHide}>
          {t.admin.secretSaved}
        </button>
      </div>
      <p role="status">{message}</p>
    </div>
  );
}
