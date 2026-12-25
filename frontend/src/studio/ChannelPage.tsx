import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { api, ApiError, unwrap, type Channel, type ChannelInput } from '../api/client.ts';
import { channelQuery, meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { AppealBox } from '../social/AppealBox.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field, TextAreaField } from '../ui/Field.tsx';
import { Form, type FieldErrors, type FormFailure } from '../ui/Form.tsx';
import { NameStatus } from '../ui/NameStatus.tsx';
import { pageTitle } from '../ui/title.ts';
import { validateChannel } from './validation.ts';

/** Creates the channel of a new author or changes the existing one. */
export function ChannelPage() {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  const channelId = user?.channelId;
  const channel = useQuery({ ...channelQuery(channelId ?? ''), enabled: Boolean(channelId) });

  return (
    <main className="page">
      <title>{pageTitle(t.studio.channel)}</title>
      {channelId ? (
        <>
          <p>
            <Link to="/studio">{t.studio.toList}</Link>
          </p>
          <h1>{t.studio.yourChannel}</h1>
          {channel.isPending && <p role="status">{t.studio.loadingChannel}</p>}
          <div role="alert">
            {channel.error && <p className="form-error">{errorMessage(channel.error)(t)}</p>}
          </div>
          {channel.data && (
            <>
              <NameStatus check={channel.data.check} note={t.studio.oldNameShown} />
              {channel.data.check?.status === 'rejected' && (
                <AppealBox contentType="channel" contentId={channel.data.id} />
              )}
              <ChannelForm channel={channel.data} />
            </>
          )}
        </>
      ) : (
        <>
          <h1>{t.studio.newChannel}</h1>
          <p className="lead">{t.studio.newChannelLead}</p>
          <ChannelForm />
        </>
      )}
    </main>
  );
}

function ChannelForm({ channel }: { channel?: Channel }) {
  const t = useMessages();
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
      submitLabel={channel ? t.common.saveChanges : t.studio.createChannel}
      read={(data) => ({
        title: String(data.get('title')).trim(),
        handle: String(data.get('handle')).trim().toLowerCase(),
        description: String(data.get('description')).trim(),
      })}
      validate={validateChannel}
      onSubmit={save}
      actions={<span role="status">{saved && t.common.saved}</span>}
    >
      {(errors) => (
        <>
          <Field
            label={t.studio.channelTitle}
            name="title"
            defaultValue={channel?.title}
            error={errors.title}
          />
          <Field
            label={t.studio.handle}
            name="handle"
            defaultValue={channel?.handle}
            autoCapitalize="none"
            spellCheck={false}
            hint={t.studio.handleHint}
            error={errors.handle}
          />
          <TextAreaField
            label={t.studio.description}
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
      return { fields: { handle: (t) => t.studio.handleTaken } };
    }
    if (error.status === 409) return { message: (t) => t.studio.hasChannel };
    if (error.status === 400) {
      const fields: FieldErrors<ChannelInput> = {};
      if (error.fields.title) fields.title = (t) => t.studio.titleRefused;
      if (error.fields.handle) fields.handle = (t) => t.studio.handleRefused;
      if (error.fields.description) fields.description = (t) => t.studio.descriptionRefused;
      if (Object.keys(fields).length > 0) return { fields };
    }
  }
  return { message: errorMessage(error) };
}
