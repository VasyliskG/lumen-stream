import type { ChannelInput, VideoInput } from '../api/client.ts';
import type { Text } from '../i18n/messages.ts';
import type { FieldErrors } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

// The limits repeat the API contract, the server checks them again.
const maxDescription = 5000;
const maxTags = 15;
const maxTagLength = 40;

function checkTitle(value: string, max: number, required: Text): Text | undefined {
  if (!value) return required;
  return characters(value) > max ? (t) => t.studio.tooLong(max) : undefined;
}

function checkDescription(value: string): Text | undefined {
  return characters(value) > maxDescription
    ? (t) => t.studio.descriptionLong(maxDescription)
    : undefined;
}

export function validateChannel(form: ChannelInput): FieldErrors<ChannelInput> {
  return onlyErrors({
    title: checkTitle(form.title, 100, (t) => t.studio.channelTitleRequired),
    handle: /^[a-z0-9_-]{3,30}$/.test(form.handle) ? undefined : (t) => t.studio.handleWrong,
    description: checkDescription(form.description),
  });
}

export function validateVideo(form: VideoInput): FieldErrors<VideoInput> {
  return onlyErrors({
    title: checkTitle(form.title, 120, (t) => t.studio.videoTitleRequired),
    description: checkDescription(form.description),
    categoryId: form.categoryId > 0 ? undefined : (t) => t.studio.categoryRequired,
    tags:
      form.tags.length > maxTags
        ? (t) => t.studio.tooManyTags(maxTags)
        : form.tags.some((tag) => characters(tag) > maxTagLength)
          ? (t) => t.studio.tagLong(maxTagLength)
          : undefined,
  });
}

/** Splits "Go, web , go" into unique tags. */
export function parseTags(value: string): string[] {
  const tags = value.split(',').map((tag) => tag.trim().toLowerCase());
  return [...new Set(tags.filter(Boolean))];
}
