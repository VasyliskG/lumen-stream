import { useMutation } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type DecisionInput, type QueueItem } from '../api/client.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { TextAreaField } from '../ui/Field.tsx';
import { Form, type FieldErrors } from '../ui/Form.tsx';
import { formatDate } from '../ui/format.ts';
import { characters, onlyErrors } from '../ui/validate.ts';
import { describeFindings, partLabel } from './findings.ts';

const maxReasonLength = 1000;

type Props = {
  item: QueueItem;
  /** The item is no longer in the queue. The text tells the moderator why. */
  onDone: (message: string, card: HTMLElement | null) => void;
};

export function QueueCard({ item, onDone }: Props) {
  const card = useRef<HTMLLIElement>(null);
  const [rejecting, setRejecting] = useState(false);
  const [failure, setFailure] = useState('');
  const { recover401 } = useSignInRedirect();
  const decision = useMutation({
    mutationFn: (body: DecisionInput) =>
      unwrap(
        api.POST('/moderation/queue/{checkId}/decision', {
          params: { path: { checkId: item.id } },
          body,
        }),
      ),
  });

  const isVideo = item.contentType === 'video';
  const title = item.texts.find(({ label }) => label === 'title')?.text ?? 'Без назви';
  const name = isVideo ? `відео «${title}»` : `коментар, автор ${item.author.displayName}`;
  // The title of a video is the heading of the card.
  const texts = item.texts.filter(({ label }) => !isVideo || label !== 'title');
  const findings = describeFindings(item.findings);
  const titleId = `queue-${item.id}`;

  /** Returns what went wrong if the item stays in the queue. */
  async function decide(body: DecisionInput): Promise<string | undefined> {
    try {
      await decision.mutateAsync(body);
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof ApiError && (error.status === 409 || error.status === 404)) {
        const known = 'Рішення вже ухвалив інший модератор, або автор змінив чи видалив контент';
        onDone(`${known}. Запис прибрано з черги: ${name}.`, card.current);
        return undefined;
      }
      return errorMessage(
        error,
        'Сервіс модерації не відповідає, рішення не застосовано. Спробуйте ще раз.',
      );
    }
    onDone(`${body.outcome === 'allow' ? 'Опубліковано' : 'Відхилено'}: ${name}.`, card.current);
    return undefined;
  }

  return (
    <li ref={card} className="queue-item" tabIndex={-1} aria-labelledby={titleId}>
      <h2 id={titleId}>
        {isVideo ? <Link to={`/videos/${item.videoId}`}>{title}</Link> : 'Коментар'}
      </h2>
      <p className="queue-facts">
        <span>{isVideo ? 'Відео' : <Link to={`/videos/${item.videoId}`}>До відео</Link>}</span>
        <span>{item.author.displayName}</span>
        <span>{formatDate(item.createdAt)}</span>
      </p>

      {item.note && <p className="notice">{item.note}</p>}
      {findings.length > 0 && (
        <ul className="queue-findings" aria-label="Чому потрапило в чергу">
          {findings.map((text) => (
            <li key={text}>{text}</li>
          ))}
        </ul>
      )}
      {texts.length > 0 && (
        <dl className="queue-texts">
          {texts.map(({ label, text }) => (
            <div key={label}>
              <dt>{partLabel(label)}</dt>
              <dd>{text}</dd>
            </div>
          ))}
        </dl>
      )}
      {item.frameUrls.length > 0 && (
        <ul className="frames" aria-label="Кадри">
          {item.frameUrls.map((url, i) => (
            <li key={url}>
              <Frame url={url} name={`Кадр ${i + 1}`} />
            </li>
          ))}
        </ul>
      )}

      {rejecting ? (
        <Form<Rejection>
          submitLabel="Відхилити"
          read={(data) => ({ reason: String(data.get('reason') ?? '').trim() })}
          validate={validateRejection}
          onSubmit={async ({ reason }) => {
            const message = await decide({ outcome: 'reject', reason });
            return message ? { message } : undefined;
          }}
          actions={
            <button
              type="button"
              className="link-button"
              disabled={decision.isPending}
              onClick={() => setRejecting(false)}
            >
              Скасувати
            </button>
          }
        >
          {(errors) => (
            <TextAreaField
              label="Причина відхилення"
              name="reason"
              rows={3}
              // The moderator has just asked for this form.
              // eslint-disable-next-line jsx-a11y-x/no-autofocus
              autoFocus
              hint={isVideo ? 'Цей текст побачить автор' : undefined}
              error={errors.reason}
            />
          )}
        </Form>
      ) : (
        <>
          <div role="alert">{failure && <p className="form-error">{failure}</p>}</div>
          <div className="form-actions">
            <button
              type="button"
              className="button"
              aria-label={`Опублікувати ${name}`}
              disabled={decision.isPending}
              onClick={() => {
                setFailure('');
                void decide({ outcome: 'allow' }).then((message) => setFailure(message ?? ''));
              }}
            >
              Опублікувати
            </button>
            <button
              type="button"
              className="button button-danger"
              aria-label={`Відхилити ${name}`}
              disabled={decision.isPending}
              onClick={() => {
                setFailure('');
                setRejecting(true);
              }}
            >
              Відхилити
            </button>
          </div>
        </>
      )}
    </li>
  );
}

/** A frame opens in full size. The link to it may have expired. */
function Frame({ url, name }: { url: string; name: string }) {
  const [failed, setFailed] = useState(false);
  if (failed) return <p className="frame-missing">{name} не завантажився</p>;
  return (
    <a href={url} target="_blank" rel="noreferrer">
      <img src={url} alt={name} loading="lazy" onError={() => setFailed(true)} />
    </a>
  );
}

type Rejection = { reason: string };

function validateRejection({ reason }: Rejection): FieldErrors<Rejection> {
  return onlyErrors({
    reason: !reason
      ? 'Напишіть, що порушено'
      : characters(reason) > maxReasonLength
        ? `Причина має бути не довша за ${maxReasonLength} символів`
        : undefined,
  });
}
