import { useState } from 'react';
import { newApi, unwrap } from '../api/client.ts';
import { useMessages, type Text } from '../i18n/messages.ts';
import { Button } from '../ui/Button.tsx';
import { Field } from '../ui/Field.tsx';
import { FormPage } from '../ui/FormPage.tsx';
import { Txt } from '../ui/Txt.tsx';
import { parseAddress } from './address.ts';
import { getSession, isDevelopment, setServer } from './session.ts';

/** Saves the address only after the platform has answered there. */
export function ServerForm({ onDone }: { onDone?: () => void }) {
  const t = useMessages();
  const [input, setInput] = useState(getSession().server ?? '');
  const [error, setError] = useState<{ text: Text }>();
  const [isChecking, setChecking] = useState(false);

  async function connect() {
    const address = parseAddress(input, isDevelopment);
    if ('error' in address) return setError({ text: address.error });
    setError(undefined);
    setChecking(true);
    try {
      const { name } = await unwrap(newApi(address.server).GET('/version'));
      if (name !== 'lumen-stream') throw new Error('Another service');
      setServer(address.server);
      onDone?.();
    } catch {
      setError({ text: (t) => t.mobile.serverUnknown });
    } finally {
      setChecking(false);
    }
  }

  return (
    <FormPage>
      <Field
        testID="server"
        label={t.mobile.server}
        hint={isDevelopment ? t.mobile.serverHintDevelopment : t.mobile.serverHint}
        error={error?.text}
        value={input}
        onChangeText={setInput}
        onSubmitEditing={() => void connect()}
        autoCapitalize="none"
        autoCorrect={false}
        inputMode="url"
      />
      {getSession().token && <Txt tone="muted">{t.mobile.serverSignsOut}</Txt>}
      <Button
        label={isChecking ? t.common.wait : t.mobile.connect}
        isDisabled={isChecking}
        onPress={() => void connect()}
      />
    </FormPage>
  );
}
