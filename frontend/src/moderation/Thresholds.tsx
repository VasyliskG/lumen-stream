import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { api, unwrap, type Threshold } from '../api/client.ts';
import { thresholdsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field } from '../ui/Field.tsx';
import { Form, type FieldErrors, type FormFailure } from '../ui/Form.tsx';
import { noService } from './rules.ts';
import { Scale, Zones } from './Scale.tsx';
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
  const t = useMessages();
  const { data, error, isPending } = useQuery(thresholdsQuery);
  // Another number starts the form again with the saved values.
  const [version, setVersion] = useState(0);

  return (
    <section className="settings-section" aria-labelledby="thresholds-title">
      <h2 id="thresholds-title">{t.moderation.thresholdsTitle}</h2>
      <p>{t.moderation.thresholdsLead}</p>
      <p>{t.moderation.thresholdsDefault}</p>
      {isPending && <p role="status">{t.moderation.loadingThresholds}</p>}
      <div role="alert">
        {error && <p className="form-error">{errorMessage(error, noService)(t)}</p>}
      </div>
      {data && (
        <ThresholdsForm key={version} initial={data} onReload={() => setVersion((n) => n + 1)} />
      )}
    </section>
  );
}

function ThresholdsForm({ initial, onReload }: { initial: Threshold[]; onReload: () => void }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  // What the server had when the moderator last saw it. The query may load newer
  // values in the background, and they must not pass for the seen ones.
  const [seen, setSeen] = useState(initial);
  const [rows, setRows] = useState<Row[]>(() =>
    initial.map((threshold, key) => ({ key, threshold })),
  );
  const nextKey = useRef(initial.length);
  const [message, setMessage] = useText();
  const add = useRef<HTMLButtonElement>(null);

  async function save(typed: Typed): Promise<FormFailure<Typed> | undefined> {
    setMessage();
    try {
      const current = await queryClient.fetchQuery({ ...thresholdsQuery, staleTime: 0 });
      if (!sameThresholds(current, seen)) {
        setSeen(current);
        return {
          message: (t) =>
            t.moderation.thresholdsChanged(describeThresholds(t, current), (text) => (
              <button type="button" className="link-button" onClick={onReload}>
                {text}
              </button>
            )),
        };
      }
      const saved = await unwrap(
        api.PUT('/moderation/thresholds', { body: toThresholds(rows, typed) }),
      );
      await queryClient.cancelQueries(thresholdsQuery);
      queryClient.setQueryData(thresholdsQuery.queryKey, saved);
      setSeen(saved);
      setMessage((t) => t.moderation.thresholdsSaved);
    } catch (error) {
      return recover401(error) ? undefined : thresholdsFailure(error, rows);
    }
    return undefined;
  }

  return (
    <>
      <Form<Typed>
        submitLabel={t.moderation.saveThresholds}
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
                setMessage();
                setRows([...rows, { key: nextKey.current++ }]);
              }}
            >
              {t.moderation.addCategory}
            </button>
          )
        }
      >
        {(errors) => (
          <>
            {rows.length === 0 && <p className="playlist-facts">{t.moderation.onlyDefaults}</p>}
            <ul className="thresholds">
              {rows.map((row) => (
                <li key={row.key} className="threshold">
                  <Field
                    label={t.moderation.category}
                    name={fieldName(row, 'category')}
                    autoComplete="off"
                    defaultValue={row.threshold?.category}
                    // A new row appears after a click on the button.
                    autoFocus={!row.threshold}
                    error={errors[fieldName(row, 'category')]}
                  />
                  <Limits row={row} errors={errors} />
                  <button
                    type="button"
                    className="link-button danger"
                    onClick={() => {
                      setMessage((t) => t.moderation.categoryRemoved);
                      setRows(rows.filter(({ key }) => key !== row.key));
                      add.current?.focus();
                    }}
                  >
                    {t.moderation.removeCategory}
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

/** Two limits on one scale. The numbers beside it are what the form sends. */
function Limits({ row, errors }: { row: Row; errors: FieldErrors<Typed> }) {
  const t = useMessages();
  const [review, setReview] = useState(() => String(toPercent(row.threshold?.reviewAt ?? 0.5)));
  const [reject, setReject] = useState(() => String(toPercent(row.threshold?.rejectAt ?? 0.9)));
  // While a number is being typed in, the scale shows the nearest possible picture.
  const rejectAt = toScale(reject, 100);
  const reviewAt = Math.min(toScale(review, 0), rejectAt);

  return (
    <>
      <Field
        type="number"
        min={0}
        max={100}
        step="any"
        label={t.moderation.reviewFrom}
        name={fieldName(row, 'reviewAt')}
        value={review}
        onChange={({ target }) => setReview(target.value)}
        error={errors[fieldName(row, 'reviewAt')]}
      />
      <Field
        type="number"
        min={0}
        max={100}
        step="any"
        label={t.moderation.rejectFrom}
        name={fieldName(row, 'rejectAt')}
        value={reject}
        onChange={({ target }) => setReject(target.value)}
        error={errors[fieldName(row, 'rejectAt')]}
      />
      <div className="limits">
        <div className="limits-line">
          <Scale review={reviewAt} reject={rejectAt} />
          {/* Without names, so the form does not send them. */}
          <input
            type="range"
            // Both handles may stand at the right end, and only this one can leave it.
            className={reviewAt > 50 ? 'range-above' : undefined}
            aria-label={t.moderation.reviewFrom}
            aria-valuetext={t.format.percent(reviewAt / 100)}
            value={reviewAt}
            onChange={({ target }) => setReview(String(Math.min(Number(target.value), rejectAt)))}
          />
          <input
            type="range"
            aria-label={t.moderation.rejectFrom}
            aria-valuetext={t.format.percent(rejectAt / 100)}
            value={rejectAt}
            onChange={({ target }) => setReject(String(Math.max(Number(target.value), reviewAt)))}
          />
        </div>
        <Zones review={reviewAt} reject={rejectAt} />
      </div>
    </>
  );
}

function toScale(text: string, otherwise: number) {
  const n = Number(text);
  return text === '' || Number.isNaN(n) ? otherwise : Math.min(100, Math.max(0, n));
}
