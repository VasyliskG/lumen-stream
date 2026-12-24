import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { api, unwrap, type Threshold } from '../api/client.ts';
import { thresholdsQuery } from '../api/queries.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { noService } from './rules.ts';
import {
  describeThresholds,
  fieldName,
  maxThresholds,
  readThresholds,
  sameThresholds,
  thresholdsFailure,
  toPercent,
  toThresholds,
  validateThresholds,
  type Row,
  type Typed,
} from './thresholdInput.ts';

export function Thresholds() {
  const { data, error, isPending } = useQuery(thresholdsQuery);
  // Another number starts the form again with the saved values.
  const [version, setVersion] = useState(0);

  return (
    <section className="settings-section" aria-labelledby="thresholds-title">
      <h2 id="thresholds-title">Пороги для категорій</h2>
      <p>
        Автоматичні аналізатори називають категорію порушення й упевненість у ній. Пороги
        визначають, з якої впевненості контент іде модератору, а з якої відхиляється. На правила для
        текстів вони не впливають.
      </p>
      <p>
        Категорія, якої тут немає, має типові значення: на перевірку від 50&nbsp;%, відхилити від
        90&nbsp;%.
      </p>
      {isPending && <p role="status">Завантажуємо пороги…</p>}
      <div role="alert">
        {error && <p className="form-error">{errorMessage(error, noService)}</p>}
      </div>
      {data && (
        <ThresholdsForm key={version} initial={data} onReload={() => setVersion((n) => n + 1)} />
      )}
    </section>
  );
}

function ThresholdsForm({ initial, onReload }: { initial: Threshold[]; onReload: () => void }) {
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  // What the server had when the moderator last saw it. The query may load newer
  // values in the background, and they must not pass for the seen ones.
  const [seen, setSeen] = useState(initial);
  const [rows, setRows] = useState<Row[]>(() =>
    initial.map((threshold, key) => ({ key, threshold })),
  );
  const nextKey = useRef(initial.length);
  const [message, setMessage] = useState('');
  const add = useRef<HTMLButtonElement>(null);

  async function save(typed: Typed): Promise<FormFailure<Typed> | undefined> {
    setMessage('');
    try {
      const current = await queryClient.fetchQuery({ ...thresholdsQuery, staleTime: 0 });
      if (!sameThresholds(current, seen)) {
        setSeen(current);
        return {
          message: (
            <>
              Поки ви редагували, пороги змінили. Зараз збережено: {describeThresholds(current)}.
              Збережіть ще раз, щоб замінити їх своїми, або{' '}
              <button type="button" className="link-button" onClick={onReload}>
                покажіть збережені
              </button>
              .
            </>
          ),
        };
      }
      const saved = await unwrap(
        api.PUT('/moderation/thresholds', { body: toThresholds(rows, typed) }),
      );
      await queryClient.cancelQueries(thresholdsQuery);
      queryClient.setQueryData(thresholdsQuery.queryKey, saved);
      setSeen(saved);
      setMessage('Пороги збережено.');
    } catch (error) {
      return recover401(error) ? undefined : thresholdsFailure(error, rows);
    }
    return undefined;
  }

  return (
    <>
      <Form<Typed>
        submitLabel="Зберегти пороги"
        read={readThresholds}
        validate={(typed) => validateThresholds(rows, typed)}
        onSubmit={save}
        actions={
          rows.length < maxThresholds && (
            <button
              ref={add}
              type="button"
              className="link-button"
              onClick={() => {
                setMessage('');
                setRows([...rows, { key: nextKey.current++ }]);
              }}
            >
              Додати категорію
            </button>
          )
        }
      >
        {(errors) => (
          <>
            {rows.length === 0 && (
              <p className="playlist-facts">Для всіх категорій діють типові значення.</p>
            )}
            <ul className="thresholds">
              {rows.map((row) => (
                <li key={row.key} className="threshold">
                  <Field
                    label="Категорія"
                    name={fieldName(row, 'category')}
                    autoComplete="off"
                    defaultValue={row.threshold?.category}
                    // A new row appears after a click on the button.
                    autoFocus={!row.threshold}
                    error={errors[fieldName(row, 'category')]}
                  />
                  <Percent
                    label="На перевірку від"
                    name={fieldName(row, 'reviewAt')}
                    share={row.threshold?.reviewAt ?? 0.5}
                    error={errors[fieldName(row, 'reviewAt')]}
                  />
                  <Percent
                    label="Відхиляти від"
                    name={fieldName(row, 'rejectAt')}
                    share={row.threshold?.rejectAt ?? 0.9}
                    error={errors[fieldName(row, 'rejectAt')]}
                  />
                  <button
                    type="button"
                    className="link-button danger"
                    onClick={() => {
                      setMessage('Категорію прибрано. Збережіть пороги, щоб зміна подіяла.');
                      setRows(rows.filter(({ key }) => key !== row.key));
                      add.current?.focus();
                    }}
                  >
                    Прибрати категорію
                  </button>
                </li>
              ))}
            </ul>
          </>
        )}
      </Form>
      <p role="status" className="queue-notice">
        {message}
      </p>
    </>
  );
}

type PercentProps = { label: string; name: string; share: number; error?: string };

function Percent({ share, ...field }: PercentProps) {
  return (
    <Field type="number" min={0} max={100} step="any" defaultValue={toPercent(share)} {...field} />
  );
}
