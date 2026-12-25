import { useMutation } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type DecisionInput, type QueueItem } from '../api/client.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { TextAreaField } from '../ui/Field.tsx';
import { Form, type FieldErrors } from '../ui/Form.tsx';
import { reasonText } from '../ui/reasonText.ts';
import { characters, onlyErrors } from '../ui/validate.ts';
import { describeFindings, partLabel } from './findings.ts';

const maxReasonLength = 1000;

type Props = {
  item: QueueItem;
  /** The item is no longer in the queue. The text tells the moderator why. */
  onDone: (message: Text, card: HTMLElement | null) => void;
};

export function QueueCard({ item, onDone }: Props) {
  const t = useMessages();
  const card = useRef<HTMLLIElement>(null);
  const [rejecting, setRejecting] = useState(false);
  const [failure, setFailure] = useText();
  const { recover401 } = useSignInRedirect();
  const decision = useMutation({
    mutationFn: (body: DecisionInput) =>
      unwrap(
        api.POST('/moderation/queue/{itemId}/decision', {
          params: { path: { itemId: item.id } },
          body,
        }),
      ),
  });

  const { contentType, contentVersion, source, reports, appeal } = item;
  const isComment = contentType === 'comment';
  const ownTitle = item.texts.find(({ label }) => label === 'title')?.text;
  const title = ownTitle ?? t.moderation.untitled;
  const nameIn: Text = ({ moderation }) =>
    isComment
      ? moderation.commentName(item.author.displayName)
      : moderation.names[contentType](ownTitle ?? moderation.untitled);
  const name = nameIn(t);
  // The title is the heading of the card.
  const texts = item.texts.filter(({ label }) => isComment || label !== 'title');
  // Nobody but the owner can open a playlist that waits.
  const page = { video: `/videos/${item.contentId}`, channel: `/channels/${item.contentId}` };
  const findings = describeFindings(t, item.findings);
  const titleId = `queue-${item.id}`;

  /** Returns what went wrong if the item stays in the queue. */
  async function decide(body: DecisionInput): Promise<Text | undefined> {
    try {
      await decision.mutateAsync(body);
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof ApiError && (error.status === 409 || error.status === 404)) {
        // A report stays in the queue if the author has changed the content.
        onDone(
          (t) =>
            source === 'report' && error.status === 409
              ? t.moderation.reportChanged(nameIn(t))
              : t.moderation.alreadyDecided(nameIn(t)),
          card.current,
        );
        return undefined;
      }
      if (error instanceof ApiError && error.code === 'other_moderator') {
        return (t) => t.moderation.otherModerator;
      }
      return errorMessage(error, (t) => t.moderation.notDecided);
    }
    onDone(
      (t) =>
        body.outcome === 'allow'
          ? t.moderation.published[source](nameIn(t))
          : t.moderation.rejected[source](nameIn(t)),
      card.current,
    );
    return undefined;
  }

  return (
    <li ref={card} className="queue-item" tabIndex={-1} aria-labelledby={titleId}>
      <h2 id={titleId}>
        {isComment ? (
          t.moderation.comment
        ) : contentType === 'playlist' ? (
          title
        ) : (
          <Link to={page[contentType]}>{title}</Link>
        )}
      </h2>
      <p className="queue-facts">
        <span className="queue-source">{t.moderation.sources[source]}</span>
        <span>
          {isComment ? (
            <Link to={`/videos/${item.videoId}`}>{t.moderation.toVideo}</Link>
          ) : (
            t.moderation.contentTypes[contentType]
          )}
        </span>
        <span>{item.author.displayName}</span>
        <span>{t.format.date(item.createdAt)}</span>
      </p>

      {item.note && <p className="notice">{reasonText(t, item.note)}</p>}
      {appeal && (
        <dl className="queue-texts">
          <div>
            <dt>{t.moderation.appealText}</dt>
            <dd>{appeal.text}</dd>
          </div>
          <div>
            <dt>
              {appeal.isRejectedByPerson
                ? t.moderation.rejectedByPerson
                : t.moderation.rejectedAutomatically}
            </dt>
            <dd>{reasonText(t, appeal.rejectionReason)}</dd>
          </div>
        </dl>
      )}
      {reports && <Reports reports={reports} />}
      {findings.length > 0 && (
        <ul className="queue-findings" aria-label={t.moderation.whyInQueue}>
          {findings.map((text) => (
            <li key={text}>{text}</li>
          ))}
        </ul>
      )}
      {texts.length > 0 && (
        <dl className="queue-texts">
          {texts.map(({ label, text }) => (
            <div key={label}>
              <dt>{partLabel(t, label)}</dt>
              <dd>{text}</dd>
            </div>
          ))}
        </dl>
      )}
      {item.frameUrls.length > 0 && (
        <ul className="frames" aria-label={t.moderation.frames}>
          {item.frameUrls.map((url, i) => (
            <li key={url}>
              <Frame url={url} n={i + 1} />
            </li>
          ))}
        </ul>
      )}

      {!item.canDecide ? (
        <p className="notice">{t.moderation.otherModerator}</p>
      ) : rejecting ? (
        <Form<Rejection>
          submitLabel={t.moderation.reject[source]}
          read={(data) => ({ reason: String(data.get('reason') ?? '').trim() })}
          validate={validateRejection}
          onSubmit={async ({ reason }) => {
            const message = await decide({ outcome: 'reject', reason, contentVersion });
            return message ? { message } : undefined;
          }}
          actions={
            <button
              type="button"
              className="link-button"
              disabled={decision.isPending}
              onClick={() => setRejecting(false)}
            >
              {t.common.cancel}
            </button>
          }
        >
          {(errors) => (
            <TextAreaField
              label={source === 'appeal' ? t.moderation.appealAnswer : t.moderation.rejectReason}
              name="reason"
              rows={3}
              // The moderator has just asked for this form.
              // eslint-disable-next-line jsx-a11y-x/no-autofocus
              autoFocus
              hint={t.moderation.rejectReasonHint}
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
              aria-label={t.moderation.publishItem[source](name)}
              disabled={decision.isPending}
              onClick={() => {
                setFailure();
                void decide({ outcome: 'allow', contentVersion }).then(setFailure);
              }}
            >
              {t.moderation.publish[source]}
            </button>
            <button
              type="button"
              className="button button-danger"
              aria-label={t.moderation.rejectItem[source](name)}
              disabled={decision.isPending}
              onClick={() => {
                setFailure();
                setRejecting(true);
              }}
            >
              {t.moderation.reject[source]}
            </button>
          </div>
        </>
      )}
    </li>
  );
}

/** What viewers say. Moderators do not see who they are. */
function Reports({ reports }: { reports: NonNullable<QueueItem['reports']> }) {
  const t = useMessages();
  return (
    <div className="queue-reports">
      <p>{t.moderation.reportedBy(reports.people)}</p>
      <ul className="queue-findings" aria-label={t.moderation.reportReasons}>
        {reports.reasons.map(({ reason, people }) => (
          <li key={reason}>{t.moderation.reasonCount(t.social.reportReasons[reason], people)}</li>
        ))}
      </ul>
      {reports.details.length > 0 && (
        <ul className="queue-details" aria-label={t.moderation.reportDetails}>
          {reports.details.map((text, i) => (
            // Two people can write the same.
            <li key={i}>{text}</li>
          ))}
        </ul>
      )}
      {reports.isOutdated && <p className="notice">{t.moderation.changedAfterReports}</p>}
    </div>
  );
}

/** A frame opens in full size. The link to it may have expired. */
function Frame({ url, n }: { url: string; n: number }) {
  const t = useMessages();
  const [failed, setFailed] = useState(false);
  if (failed) return <p className="frame-missing">{t.moderation.frameFailed(n)}</p>;
  return (
    <a href={url} target="_blank" rel="noreferrer">
      <img src={url} alt={t.moderation.frame(n)} loading="lazy" onError={() => setFailed(true)} />
    </a>
  );
}

type Rejection = { reason: string };

function validateRejection({ reason }: Rejection): FieldErrors<Rejection> {
  return onlyErrors({
    reason: !reason
      ? (t) => t.moderation.rejectReasonRequired
      : characters(reason) > maxReasonLength
        ? (t) => t.moderation.rejectReasonLong(maxReasonLength)
        : undefined,
  });
}
