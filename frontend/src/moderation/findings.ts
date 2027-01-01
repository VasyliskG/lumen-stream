import type { QueueItem, ReportInput } from '../api/client.ts';
import { labelOf, type Messages } from '../i18n/messages.ts';
import { reasonText } from '../ui/reasonText.ts';
import { foundLimit, foundSimilarWord, foundStopWord } from './highlight.ts';

export const categoryLabel = (t: Messages, category: string): string =>
  labelOf(t.moderation.categories, category) ?? category;

export const partLabel = (t: Messages, label: string): string =>
  labelOf(t.moderation.parts, label) ?? label;

type Finding = QueueItem['findings'][number];

/** Only a model has a confidence that is compared with the thresholds. */
export const isByModel = ({ analyzer, category }: Pick<Finding, 'analyzer' | 'category'>) =>
  analyzer !== 'rules' && category !== 'unchecked';

/** The service explains its findings in English, for any application. */
function explain(t: Messages, { analyzer, category, confidence, explanation }: Finding): string {
  const word = foundStopWord(explanation);
  if (word) return t.moderation.foundWord(word);
  const similar = foundSimilarWord(explanation);
  if (similar) return t.moderation.foundSimilarWord(similar);
  const limit = foundLimit(explanation);
  if (limit) {
    return limit.what === 'links'
      ? t.moderation.foundLinks(limit.found, limit.max)
      : t.moderation.foundCharacters(limit.found, limit.max);
  }
  const name = labelOf(t.moderation.categories, category)?.toLowerCase() ?? category;
  if (!isByModel({ analyzer, category })) return name;
  return t.moderation.foundByModel(name, confidence);
}

/** One line for each problem. The same problem of several frames is told once. */
export function describeFindings(t: Messages, findings: Finding[]): string[] {
  return [
    ...new Set(findings.map((f) => t.moderation.finding(partLabel(t, f.label), explain(t, f)))),
  ];
}

/** What was heard in the video, in the order of time. The times are whole seconds, so
 * the text and the address of a link agree. */
export function heardFindings(t: Messages, findings: Finding[]) {
  return findings
    .flatMap((f) =>
      f.speech
        ? [
            {
              phrase: f.speech.phrase,
              startMs: Math.floor(f.speech.startMs / 1000) * 1000,
              problem: explain(t, f),
            },
          ]
        : [],
    )
    .sort((a, b) => a.startMs - b.startMs);
}

/** What the model suspects, the surest first. Of several frames the worst one counts. */
export function modelScores(findings: Finding[]): Finding[] {
  const worst = new Map<string, Finding>();
  for (const finding of findings.filter(isByModel)) {
    const key = `${finding.label} ${finding.category}`;
    const known = worst.get(key);
    if (!known || known.confidence < finding.confidence) worst.set(key, finding);
  }
  return [...worst.values()].sort((a, b) => b.confidence - a.confidence);
}

export type Cause = 'rule' | 'model' | 'unchecked' | 'report' | 'appeal';

/** What has brought the item to the queue, in a word or two. */
export function causesOf({ source, findings, note, reports }: QueueItem): Cause[] {
  const causes = new Set<Cause>();
  if (source !== 'check') causes.add(source);
  for (const finding of findings) {
    if (isByModel(finding)) causes.add('model');
    else causes.add(finding.analyzer === 'rules' ? 'rule' : 'unchecked');
  }
  if (reports || note === 'reported_before') causes.add('report');
  if (causes.size === 0) causes.add('unchecked');
  return [...causes];
}

/** One line for the list: what to look at first. */
export function summaryOf(t: Messages, item: QueueItem): string {
  if (item.appeal) return item.appeal.text;
  const lines = [
    ...(item.reports?.reasons.map(({ reason }) => t.social.reportReasons[reason]) ?? []),
    ...describeFindings(t, item.findings),
    ...(item.note ? [reasonText(t, item.note)] : []),
  ];
  return lines.join('; ');
}

/** Nobody should meet such frames without a warning. The server does not tell which of
 * the frames is suspicious, so all of them are. */
export function hasSensitiveFrames({ findings, reports, appeal, hasDetails }: QueueItem): boolean {
  return (
    !hasDetails ||
    findings.some(({ label }) => label === 'frame' || label === 'image') ||
    Boolean(reports?.reasons.some(({ reason }) => !harmless.includes(reason))) ||
    // The words of a moderator can be about anything.
    Boolean(
      appeal && (appeal.isRejectedByPerson || framesRejected.includes(appeal.rejectionReason)),
    )
  );
}

const harmless: ReportInput['reason'][] = ['spam', 'insult', 'copyright'];
const framesRejected = ['video_frames', 'video_violation', 'video_not_checked'];
