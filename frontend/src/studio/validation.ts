import type { ChannelInput, VideoInput } from '../api/client.ts';
import type { FieldErrors } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

// The limits repeat the API contract, the server checks them again.
const maxDescription = 5000;
const maxTags = 15;
const maxTagLength = 40;

function text(value: string, name: string, max: number): string | undefined {
  if (!value) return `Введіть ${name}`;
  return characters(value) > max ? `Щонайбільше ${max} символів` : undefined;
}

function checkDescription(value: string): string | undefined {
  return characters(value) > maxDescription
    ? `Опис задовгий: щонайбільше ${maxDescription} символів`
    : undefined;
}

export function validateChannel(form: ChannelInput): FieldErrors<ChannelInput> {
  return onlyErrors({
    title: text(form.title, 'назву каналу', 100),
    handle: /^[a-z0-9_-]{3,30}$/.test(form.handle)
      ? undefined
      : 'Від 3 до 30 символів: малі латинські літери, цифри, «_» і «-»',
    description: checkDescription(form.description),
  });
}

export function validateVideo(form: VideoInput): FieldErrors<VideoInput> {
  return onlyErrors({
    title: text(form.title, 'назву відео', 120),
    description: checkDescription(form.description),
    categoryId: form.categoryId > 0 ? undefined : 'Виберіть категорію',
    tags:
      form.tags.length > maxTags
        ? `Щонайбільше ${maxTags} тегів`
        : form.tags.some((tag) => characters(tag) > maxTagLength)
          ? `Тег задовгий: щонайбільше ${maxTagLength} символів`
          : undefined,
  });
}

/** Splits "Go, веб , go" into unique tags. */
export function parseTags(value: string): string[] {
  const tags = value.split(',').map((tag) => tag.trim().toLowerCase());
  return [...new Set(tags.filter(Boolean))];
}
