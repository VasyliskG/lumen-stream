import createClient from 'openapi-fetch';
import type { components, paths } from './platform.ts';

export type AdminUser = components['schemas']['AdminUser'];
export type ApiKey = components['schemas']['ApiKey'];
export type AppealInput = components['schemas']['AppealInput'];
export type AuditEntry = components['schemas']['AuditEntry'];
export type Category = components['schemas']['Category'];
export type Client = components['schemas']['Client'];
export type ClientInput = components['schemas']['ClientInput'];
export type PasswordChange = NonNullable<
  paths['/me/password']['put']['requestBody']
>['content']['application/json'];
export type Role = components['schemas']['Role'];
export type Scope = components['schemas']['Scope'];
export type User = components['schemas']['User'];
export type Registration = components['schemas']['Registration'];
export type Credentials = components['schemas']['Credentials'];
export type Channel = components['schemas']['Channel'];
export type ChannelInput = components['schemas']['ChannelInput'];
export type Comment = components['schemas']['Comment'];
export type CommentInput = components['schemas']['CommentInput'];
export type CommentPage = components['schemas']['CommentPage'];
export type ContentType = components['schemas']['ContentType'];
export type FeedItem = components['schemas']['FeedItem'];
export type HistoryItem = components['schemas']['HistoryItem'];
export type DecisionInput = components['schemas']['DecisionInput'];
export type NameCheck = components['schemas']['NameCheck'];
export type Notification = components['schemas']['Notification'];
export type Playlist = components['schemas']['Playlist'];
export type PlaylistDetails = components['schemas']['PlaylistDetails'];
export type PlaylistInput = components['schemas']['PlaylistInput'];
export type Poll = components['schemas']['Poll'];
export type Post = components['schemas']['Post'];
export type PostImageType = components['schemas']['PostImageRequest']['contentType'];
export type PostInput = components['schemas']['PostInput'];
export type QueueItem = components['schemas']['QueueItem'];
export type QueueSource = components['schemas']['QueueSource'];
export type ReasonCode = components['schemas']['ReasonCode'];
export type ReportInput = components['schemas']['ReportInput'];
export type Rule = components['schemas']['Rule'];
export type RuleInput = components['schemas']['RuleInput'];
export type DayViews = components['schemas']['DayViews'];
export type StudioVideo = components['schemas']['StudioVideo'];
export type Subtitles = components['schemas']['Subtitles'];
export type Threshold = components['schemas']['Threshold'];
export type Video = components['schemas']['Video'];
export type VideoCard = components['schemas']['VideoCard'];
export type VideoInput = components['schemas']['VideoInput'];
export type VideoStatus = components['schemas']['VideoStatus'];
export type VideoStats = components['schemas']['VideoStats'];
export type ChannelStats = components['schemas']['ChannelStats'];
/** The last days, everything, or the days between two dates. */
export type StatsPeriod = { days: StatsDays } | { allTime: true } | { from: string; to: string };
export type ViewSource = components['schemas']['ViewSource'];
export type StatsDays = components['parameters']['StatsDays'];
export type WatchEvent = components['schemas']['WatchEventInput'];
export type Short = components['schemas']['Short'];
export type SourceType = components['schemas']['UploadRequest']['contentType'];
export type VideoFilter = NonNullable<paths['/videos']['get']['parameters']['query']>;
type ErrorBody = components['schemas']['Error'];

export const api = createClient<paths>({
  baseUrl: `${window.location.origin}/api/v1`,
  // Looked up on every call, so tests can replace it.
  fetch: (request) => globalThis.fetch(request),
});

/** A response with an error status. `status` tells the reason. */
export class ApiError extends Error {
  readonly status: number;
  readonly fields: Record<string, string>;
  /** Tells apart the reasons that share a status. */
  readonly code: ErrorBody['code'];
  readonly retryAfterSeconds: number | null;

  constructor(response: Response, body: ErrorBody | undefined) {
    super(body?.error ?? `HTTP ${response.status}`);
    this.name = 'ApiError';
    this.status = response.status;
    this.fields = body?.fields ?? {};
    this.code = body?.code;
    const retryAfter = Number(response.headers.get('Retry-After'));
    this.retryAfterSeconds = retryAfter > 0 ? retryAfter : null;
  }
}

type Result<T> = { data?: T; error?: unknown; response: Response };

/** Returns the data or throws ApiError. */
export async function unwrap<T>(request: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await request;
  if (!response.ok) {
    throw new ApiError(response, isErrorBody(error) ? error : undefined);
  }
  return data as T;
}

function isErrorBody(value: unknown): value is ErrorBody {
  return typeof value === 'object' && value !== null && 'error' in value;
}
