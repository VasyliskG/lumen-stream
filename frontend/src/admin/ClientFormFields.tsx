import type { Client } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Field } from '../ui/Field.tsx';
import type { FieldErrors } from '../ui/Form.tsx';
import type { ClientFields } from './clients.ts';

const defaultLimit = 60;

type Props = { client?: Client; errors: FieldErrors<ClientFields> };

export function ClientFormFields({ client, errors }: Props) {
  const t = useMessages();
  return (
    <>
      <Field
        label={t.admin.clientName}
        name="name"
        autoComplete="off"
        defaultValue={client?.name}
        error={errors.name}
      />
      <Field
        label={t.admin.limit}
        name="requestsPerMinute"
        inputMode="numeric"
        autoComplete="off"
        defaultValue={client?.requestsPerMinute ?? defaultLimit}
        error={errors.requestsPerMinute}
      />
    </>
  );
}
