import type { AuditEntry, Rule, Threshold } from '../api/client.ts';
import { labelOf, type Messages } from '../i18n/messages.ts';
import { ruleName } from '../moderation/rules.ts';
import { describeThresholds } from '../moderation/thresholdInput.ts';
import { reasonText } from '../ui/reasonText.ts';

type Values = Record<string, unknown>;

/** One line of the details: a value, or how it has changed. */
export type Fact = { label: string; text: string };

const isValues = (value: unknown): value is Values =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

/** Who did it. Only roles can be changed from the command line. */
export function actorName(t: Messages, { action, actorId, actorName }: AuditEntry): string {
  if (actorName) return actorName;
  return action === 'user.update' && !actorId ? t.admin.commandLine : t.admin.unknownActor;
}

/** What was done, in one sentence. An unknown action is shown as its code. */
export function actionText(t: Messages, entry: AuditEntry): string {
  const { action, targetType } = entry;
  let target = targetName(t, entry);
  if (action === 'moderation.decide') {
    if (targetType === 'video') return t.admin.decidedVideo(target);
    if (targetType === 'comment') return t.admin.decidedComment(target);
    if (targetType === 'post') return t.admin.decidedPost(target);
    if (targetType === 'channel') return t.admin.decidedChannel(target);
    if (targetType === 'playlist') return t.admin.decidedPlaylist(target);
    if (targetType === 'subtitles') return t.admin.decidedSubtitles(target);
  }
  if (['report.decide', 'appeal.create', 'appeal.decide'].includes(action)) {
    const things: Record<string, (target: string) => string> = t.admin.things;
    target = things[targetType]?.(target) ?? target;
  }
  const actions: Record<string, (target: string) => string> = t.admin.actions;
  return Object.hasOwn(actions, action) ? (actions[action]?.(target) ?? action) : action;
}

function targetName(t: Messages, { details, targetType, targetName, targetId }: AuditEntry) {
  if (targetName) return targetName;
  // The old name comes first: it is the one that others remember.
  const values = [details.before, details.after].find(isValues);
  if (values) {
    const { name, nameEn, prefix, client, kind, value } = values;
    if (typeof name === 'string') {
      return t.common.categoryName({ name, nameEn: typeof nameEn === 'string' ? nameEn : null });
    }
    if (typeof prefix === 'string') return `${t.admin.keyStart(prefix)} (${plain(t, client)})`;
    if (typeof value === 'string') {
      return isKind(t, kind) ? ruleName(t, { kind, value }) : value;
    }
  }
  const isDeleted = [
    'user',
    'video',
    'comment',
    'post',
    'channel',
    'playlist',
    'subtitles',
  ].includes(targetType);
  return isDeleted ? t.admin.deleted(targetId) : targetId;
}

const isKind = (t: Messages, kind: unknown): kind is Rule['kind'] =>
  typeof kind === 'string' && Object.hasOwn(t.moderation.kinds, kind);

/** The sentence about a new or a deleted thing has these values already. */
const inSentence = ['name', 'value', 'client', 'prefix'];

/** A category has two names, and the sentence shows only one of them. */
const isInSentence = (key: string, targetType: string) =>
  inSentence.includes(key) && targetType !== 'category';

/** These identifiers tell nothing to people, the rest of the entry does. */
const technical = [
  'id',
  'createdAt',
  'checkId',
  'caseId',
  'contentVersion',
  'moderatorRef',
  'appliedBy',
];

export function describeDetails(t: Messages, entry: AuditEntry): Fact[] {
  const { action, details, targetType, targetId } = entry;
  const facts: Fact[] = [];
  const isKnown = action === 'moderation.decide' || Object.hasOwn(t.admin.actions, action);
  if (!isKnown) {
    const name = entry.targetName ?? targetId;
    facts.push({ label: t.admin.target, text: `${targetType}, ${name}` });
  }
  if (!('before' in details) && !('after' in details)) {
    for (const [key, value] of Object.entries(details)) {
      if (!isKnown || !technical.includes(key)) facts.push(fact(t, key, value));
    }
    return facts;
  }

  const before = named(details.before);
  const after = named(details.after);
  for (const key of new Set([...Object.keys(before ?? {}), ...Object.keys(after ?? {})])) {
    if (isKnown && technical.includes(key)) continue;
    const [old, current] = [before?.[key], after?.[key]];
    if (!before || !after) {
      if (!isKnown || !isInSentence(key, targetType))
        facts.push(fact(t, key, before ? old : current));
    } else if (JSON.stringify(old) !== JSON.stringify(current)) {
      const text = t.admin.changed(valueText(t, key, old), valueText(t, key, current));
      facts.push({ label: label(t, key), text });
    }
  }
  return facts;
}

/** Thresholds are a list without a name of its own. */
function named(state: unknown): Values | null {
  if (Array.isArray(state)) return { thresholds: state };
  return isValues(state) ? state : null;
}

const label = (t: Messages, key: string) => labelOf(t.admin.fields, key) ?? key;

const fact = (t: Messages, key: string, value: unknown): Fact => ({
  label: label(t, key),
  text: valueText(t, key, value),
});

function valueText(t: Messages, key: string, value: unknown): string {
  if (key === 'thresholds' && Array.isArray(value) && value.every(isThreshold)) {
    return describeThresholds(t, value);
  }
  if (key === 'roles' && Array.isArray(value)) {
    return plain(
      t,
      value.map((role) => labelOf(t.admin.roles, String(role)) ?? role),
    );
  }
  if (typeof value === 'string') {
    if (key === 'kind' && isKind(t, value)) return t.moderation.kinds[value].title;
    if (key === 'action') return labelOf(t.moderation.actions, value) ?? value;
    if (key === 'rejectedBy') return labelOf(t.admin.rejectedBy, value) ?? value;
    if (key === 'reason') return reasonText(t, value) || t.admin.nothing;
    if (key === 'outcome') return labelOf(t.admin.outcomes, value) ?? value;
  }
  return plain(t, value);
}

const isThreshold = (value: unknown): value is Threshold =>
  isValues(value) &&
  typeof value.category === 'string' &&
  typeof value.reviewAt === 'number' &&
  typeof value.rejectAt === 'number';

/** Any value as words, never as JSON. */
function plain(t: Messages, value: unknown): string {
  if (value === null || value === undefined || value === '') return t.admin.nothing;
  if (typeof value === 'boolean') return value ? t.admin.yes : t.admin.no;
  if (typeof value === 'number') return t.format.number(value);
  if (Array.isArray(value)) {
    return value.length ? value.map((item) => plain(t, item)).join(', ') : t.admin.nothing;
  }
  if (isValues(value)) {
    return Object.entries(value)
      .map(([key, inner]) => `${t.admin.fact(label(t, key))} ${plain(t, inner)}`)
      .join('; ');
  }
  return String(value);
}
