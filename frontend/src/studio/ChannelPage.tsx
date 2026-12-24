import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { api, ApiError, unwrap, type Channel, type ChannelInput } from '../api/client.ts';
import { channelQuery, meQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field, TextAreaField } from '../ui/Field.tsx';
import { Form, type FieldErrors, type FormFailure } from '../ui/Form.tsx';
import { validateChannel } from './validation.ts';

/** Creates the channel of a new author or changes the existing one. */
export function ChannelPage() {
  const { data: user } = useQuery(meQuery);
  const channelId = user?.channelId;
  const channel = useQuery({ ...channelQuery(channelId ?? ''), enabled: Boolean(channelId) });

  return (
    <main className="page">
      <title>Канал — lumen-stream</title>
      {channelId ? (
        <>
          <p>
            <Link to="/studio">До списку відео</Link>
          </p>
          <h1>Ваш канал</h1>
          {channel.isPending && <p role="status">Завантажуємо канал…</p>}
          <div role="alert">
            {channel.error && <p className="form-error">{errorMessage(channel.error)}</p>}
          </div>
          {channel.data && <ChannelForm channel={channel.data} />}
        </>
      ) : (
        <>
          <h1>Створіть канал</h1>
          <p className="lead">Канал — це ваша сторінка з відео. Він потрібен, щоб їх додавати.</p>
          <ChannelForm />
        </>
      )}
    </main>
  );
}

function ChannelForm({ channel }: { channel?: Channel }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [saved, setSaved] = useState(false);

  async function save(body: ChannelInput): Promise<FormFailure<ChannelInput> | undefined> {
    setSaved(false);
    try {
      if (channel) {
        const params = { path: { channelId: channel.id } };
        const updated = await unwrap(api.PUT('/channels/{channelId}', { params, body }));
        queryClient.setQueryData(channelQuery(channel.id).queryKey, updated);
        setSaved(true);
        return undefined;
      }
      const created = await unwrap(api.POST('/channels', { body }));
      queryClient.setQueryData(channelQuery(created.id).queryKey, created);
      // The user has a new role and a channel now.
      await queryClient.fetchQuery({ ...meQuery, staleTime: 0 });
      await navigate('/studio', { replace: true });
      return undefined;
    } catch (error) {
      return channelFailure(error);
    }
  }

  return (
    <Form<ChannelInput>
      submitLabel={channel ? 'Зберегти зміни' : 'Створити канал'}
      read={(data) => ({
        title: String(data.get('title')).trim(),
        handle: String(data.get('handle')).trim().toLowerCase(),
        description: String(data.get('description')).trim(),
      })}
      validate={validateChannel}
      onSubmit={save}
      actions={<span role="status">{saved && 'Збережено'}</span>}
    >
      {(errors) => (
        <>
          <Field
            label="Назва каналу"
            name="title"
            defaultValue={channel?.title}
            error={errors.title}
          />
          <Field
            label="Адреса каналу"
            name="handle"
            defaultValue={channel?.handle}
            autoCapitalize="none"
            spellCheck={false}
            hint="Коротке ім’я латиницею, наприклад karpaty-travel"
            error={errors.handle}
          />
          <TextAreaField
            label="Опис"
            name="description"
            defaultValue={channel?.description}
            error={errors.description}
          />
        </>
      )}
    </Form>
  );
}

function channelFailure(error: unknown): FormFailure<ChannelInput> {
  if (error instanceof ApiError) {
    if (error.status === 409 && error.fields.handle) {
      return { fields: { handle: 'Ця адреса вже зайнята, виберіть іншу' } };
    }
    if (error.status === 409) return { message: 'У вас уже є канал. Оновіть сторінку.' };
    if (error.status === 400) {
      const fields: FieldErrors<ChannelInput> = {};
      if (error.fields.title) fields.title = 'Ця назва не підходить, змініть її';
      if (error.fields.handle) fields.handle = 'Ця адреса не підходить, змініть її';
      if (error.fields.description) fields.description = 'Цей опис не підходить, змініть його';
      if (Object.keys(fields).length > 0) return { fields };
    }
  }
  return { message: errorMessage(error) };
}
