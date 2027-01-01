import { useMutation, useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState, type Ref } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type DecisionInput, type QueueItem } from '../api/client.ts';
import { thresholdsQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { TextAreaField } from '../ui/Field.tsx';
import { Form, type FieldErrors } from '../ui/Form.tsx';
import { reasonText } from '../ui/reasonText.ts';
import { characters, onlyErrors } from '../ui/validate.ts';
import {
  describeFindings,
  hasSensitiveFrames,
  heardFindings,
  isByModel,
  modelScores,
  partLabel,
} from './findings.ts';
import { Frames } from './Frames.tsx';
import { watchUrl } from '../watch/watchUrl.ts';
import { excerptOf, markFindings, type Piece } from './highlight.ts';
import { Score } from './Scale.tsx';
import { Key } from './Key.tsx';
import { useQueueKeys } from './useQueueKeys.ts';

const maxReasonLength = 1000;
/** The service uses these for a category without own thresholds. */
const defaultThreshold = { reviewAt: 0.5, rejectAt: 0.9 };
/** A key pressed twice must not publish the next item, which nobody has seen yet. */
const timeToSee = 400;

type Props = {
  item: QueueItem;
  ref: Ref<HTMLElement>;
  /** The item is no longer in the queue. The text tells the moderator why. */
  onDone: (message: Text) => void;
  /** Opens the next item without a decision. Missing when this one is the last. */
  onNext?: () => void;
};

/** One item of the queue with everything that a decision needs. */
export function QueueDetails({ item, ref, onDone, onNext }: Props) {
  const t = useMessages();
  const shownAt = useRef(0);
  const rejectButton = useRef<HTMLButtonElement>(null);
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
  const isPost = contentType === 'post';
  const isSubtitles = contentType === 'subtitles';
  const ownTitle = item.texts.find(({ label }) => label === 'title')?.text;
  const title = ownTitle ?? t.moderation.untitled;
  const nameIn: Text = ({ moderation }) =>
    isComment
      ? moderation.commentName(item.author.displayName)
      : isPost
        ? moderation.postName(item.author.displayName)
        : isSubtitles
          ? moderation.subtitlesName(item.author.displayName)
          : moderation.names[contentType](ownTitle ?? moderation.untitled);
  const name = nameIn(t);
  // The title is the heading of the card.
  const texts = item.texts.filter(({ label }) => isComment || label !== 'title');
  // Nobody but the owner can open a playlist that waits.
  const page = { video: `/videos/${item.contentId}`, channel: `/channels/${item.contentId}` };
  const findings = describeFindings(
    t,
    item.findings.filter((finding) => !isByModel(finding) && !finding.speech),
  );
  const heard = heardFindings(t, item.findings);
  const scores = modelScores(item.findings);
  const { data: thresholds } = useQuery({
    ...thresholdsQuery,
    enabled: scores.length > 0,
    // They change rarely, and every request spends the limit of the service.
    staleTime: 5 * 60_000,
  });
  const titleId = `details-${item.id}`;

  useEffect(() => {
    shownAt.current = Date.now();
  }, []);

  useQueueKeys({
    a: () => {
      if (Date.now() - shownAt.current >= timeToSee) approve();
    },
    r: startRejection,
  });

  function approve() {
    if (!item.canDecide || rejecting || decision.isPending) return;
    setFailure();
    void decide({ outcome: 'allow', contentVersion }).then(setFailure);
  }

  function startRejection() {
    if (!item.canDecide || decision.isPending) return;
    setFailure();
    setRejecting(true);
  }

  function cancelRejection() {
    if (decision.isPending) return;
    setRejecting(false);
    // The button appears again after the form is closed.
    setTimeout(() => rejectButton.current?.focus());
  }

  /** Returns what went wrong if the item stays in the queue. */
  async function decide(body: DecisionInput): Promise<Text | undefined> {
    try {
      await decision.mutateAsync(body);
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof ApiError && (error.status === 409 || error.status === 404)) {
        // A report stays in the queue if the author has changed the content.
        onDone((t) =>
          source === 'report' && error.status === 409
            ? t.moderation.reportChanged(nameIn(t))
            : t.moderation.alreadyDecided(nameIn(t)),
        );
        return undefined;
      }
      if (error instanceof ApiError && error.code === 'other_moderator') {
        return (t) => t.moderation.otherModerator;
      }
      return errorMessage(error, (t) => t.moderation.notDecided);
    }
    onDone((t) =>
      body.outcome === 'allow'
        ? t.moderation.published[source](nameIn(t))
        : t.moderation.rejected[source](nameIn(t)),
    );
    return undefined;
  }

  return (
    <section ref={ref} className="queue-item" tabIndex={-1} aria-labelledby={titleId}>
      <h2 id={titleId}>
        {isComment ? (
          t.moderation.comment
        ) : isPost ? (
          <Link to={`/posts/${item.contentId}`}>{t.moderation.contentTypes.post}</Link>
        ) : isSubtitles ? (
          t.moderation.contentTypes.subtitles
        ) : contentType === 'playlist' ? (
          <Marked item={item} part="title" text={title} />
        ) : (
          <Link to={page[contentType]}>
            <Marked item={item} part="title" text={title} />
          </Link>
        )}
      </h2>
      <p className="queue-facts">
        <span className="queue-source">{t.moderation.sources[source]}</span>
        <span>
          {isComment && item.postId ? (
            <Link to={`/posts/${item.postId}`}>{t.moderation.toPost}</Link>
          ) : isComment || isSubtitles ? (
            <Link to={`/videos/${item.videoId}`}>{t.moderation.toVideo}</Link>
          ) : (
            t.moderation.contentTypes[contentType]
          )}
        </span>
        <span>{item.author.displayName}</span>
        <span>{t.format.dateTime(item.createdAt)}</span>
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
      {heard.length > 0 && (
        <div className="queue-heard">
          <p>{t.moderation.heard}</p>
          <ul className="queue-findings" aria-label={t.moderation.heard}>
            {heard.map(({ startMs, phrase, problem }) => (
              <li key={`${startMs} ${problem}`}>
                <Link
                  to={watchUrl(item.contentId, undefined, startMs)}
                  aria-label={t.moderation.watchFrom(t.format.duration(startMs))}
                >
                  {t.format.duration(startMs)}
                </Link>{' '}
                {t.moderation.quote(phrase)} {problem}
              </li>
            ))}
          </ul>
          <p className="field-hint">{t.moderation.heardHint}</p>
        </div>
      )}
      {texts.map(({ label, text }) => {
        const excerpt = excerptOf(piecesOf(item, label, text));
        return (
          excerpt && (
            <p key={label} className="queue-excerpt">
              <Pieces pieces={excerpt} />
            </p>
          )
        );
      })}
      {scores.length > 0 && (
        <ul className="scores" aria-label={t.moderation.scores}>
          {scores.map(({ label, category, confidence }) => (
            <Score
              key={`${label} ${category}`}
              label={label}
              category={category}
              confidence={confidence}
              threshold={
                thresholds &&
                (thresholds.find((own) => own.category === category) ?? defaultThreshold)
              }
            />
          ))}
        </ul>
      )}
      {item.frameUrls.length > 0 && (
        <Frames urls={item.frameUrls} isSensitive={hasSensitiveFrames(item)} />
      )}
      {texts.length > 0 && (
        <dl className="queue-texts">
          {texts.map(({ label, text }) => (
            <div key={label}>
              <dt>{partLabel(t, label)}</dt>
              <dd>
                <Marked item={item} part={label} text={text} />
              </dd>
            </div>
          ))}
        </dl>
      )}

      <div className="queue-decision">
        {!item.canDecide && <p className="notice">{t.moderation.otherModerator}</p>}
        {rejecting ? (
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
                onClick={cancelRejection}
              >
                {t.common.cancel}
              </button>
            }
          >
            {(errors) => (
              <TextAreaField
                label={source === 'appeal' ? t.moderation.appealAnswer : t.moderation.rejectReason}
                name="reason"
                rows={2}
                // The moderator has just asked for this form.
                // eslint-disable-next-line jsx-a11y-x/no-autofocus
                autoFocus
                hint={t.moderation.rejectReasonHint}
                error={errors.reason}
                onKeyDown={(event) => {
                  if (event.key === 'Escape') cancelRejection();
                  if (event.key === 'Enter' && (event.ctrlKey || event.metaKey) && !event.repeat) {
                    event.currentTarget.form?.requestSubmit();
                  }
                }}
              />
            )}
          </Form>
        ) : (
          <>
            <div role="alert">{failure && <p className="form-error">{failure}</p>}</div>
            <div className="form-actions">
              {item.canDecide && (
                <>
                  {/* aria-disabled keeps the focus on the button. */}
                  <button
                    type="button"
                    className="button"
                    aria-label={t.moderation.publishItem[source](name)}
                    aria-keyshortcuts="A"
                    aria-disabled={decision.isPending}
                    onClick={approve}
                  >
                    {t.moderation.publish[source]}
                    <Key letter="A" />
                  </button>
                  <button
                    ref={rejectButton}
                    type="button"
                    className="button button-danger"
                    aria-label={t.moderation.rejectItem[source](name)}
                    aria-keyshortcuts="R"
                    aria-disabled={decision.isPending}
                    onClick={startRejection}
                  >
                    {t.moderation.reject[source]}
                    <Key letter="R" />
                  </button>
                </>
              )}
              {onNext && (
                <button
                  type="button"
                  className="button button-quiet queue-next"
                  aria-label={t.moderation.nextItem}
                  aria-keyshortcuts="J"
                  onClick={onNext}
                >
                  {t.moderation.next}
                  <Key letter="J" />
                </button>
              )}
            </div>
          </>
        )}
      </div>
    </section>
  );
}

const piecesOf = (item: QueueItem, part: string, text: string) =>
  markFindings(
    text,
    item.findings.filter(({ label }) => label === part),
  );

/** The text with the places that the rules have found. */
function Marked({ item, part, text }: { item: QueueItem; part: string; text: string }) {
  return <Pieces pieces={piecesOf(item, part, text)} />;
}

const Pieces = ({ pieces }: { pieces: Piece[] }) =>
  pieces.map(({ text, isMarked }, i) =>
    isMarked ? <mark key={i}>{text}</mark> : <span key={i}>{text}</span>,
  );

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
