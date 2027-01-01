import { useId, useRef, useState } from 'react';
import type { Post, PostInput } from '../api/client.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { DialogButton } from '../ui/DialogButton.tsx';
import { Field, TextAreaField } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { Icon } from '../ui/Icon.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { ImageDrafts } from './ImageDrafts.tsx';
import { acceptedImages, maxImages, useImageUploads } from './imageUploads.ts';
import { maxOptions, minOptions, postFailure, validatePost } from './postInput.ts';
import { VideoChoice } from './VideoChoice.tsx';

type Props = {
  /** The post that is edited. */
  post?: Post;
  submitLabel: string;
  onSave: (body: PostInput) => Promise<void>;
  onCancel?: () => void;
};

type Option = { key: string; text: string };
const newOption = (text = ''): Option => ({ key: crypto.randomUUID(), text });

/** A new post or changes of an old one: a text with images and a video, or a poll. */
export function PostForm({ post, submitLabel, onSave, onCancel }: Props) {
  const t = useMessages();
  const { recover401 } = useSignInRedirect();
  const { images, add, remove, ready } = useImageUploads(post?.images ?? []);
  const [imageProblem, setImageProblem] = useText();
  const [video, setVideo] = useState(post?.video ?? null);
  // Null means that the post is not a poll.
  const [options, setOptions] = useState<Option[] | null>(
    () => post?.poll?.options.map(({ text }) => newOption(text)) ?? null,
  );
  // People have voted for these words, so the server does not let them change.
  const isFrozen = Boolean(post?.publishedAt);
  const fileInput = useRef<HTMLInputElement>(null);
  const tools = useRef<HTMLDivElement>(null);
  const optionsErrorId = useId();

  /** The button that had the focus is gone, so the next one in the form gets it. */
  function focusTools() {
    setTimeout(() => tools.current?.querySelector('button')?.focus());
  }

  async function submit(values: PostInput): Promise<FormFailure<PostInput> | undefined> {
    const imageIds = options ? [] : await ready();
    if (!imageIds) return { message: (t) => t.community.imagesFailed };
    try {
      await onSave({ ...values, imageIds });
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      return postFailure(error, !post);
    }
  }

  const videoLabel = (
    <>
      <Icon name="video" />
      {t.community.addVideo}
    </>
  );

  return (
    <Form<PostInput>
      submitLabel={submitLabel}
      read={(data) => ({
        body: String(data.get('body') ?? '').trim(),
        imageIds: [],
        videoId: options ? null : (video?.id ?? null),
        options: !options
          ? []
          : isFrozen
            ? options.map(({ text }) => text)
            : data
                .getAll('options')
                .map((text) => String(text).trim())
                .filter(Boolean),
      })}
      validate={(values) => validatePost(values, options !== null)}
      onSubmit={submit}
      actions={
        onCancel && (
          <button type="button" className="link-button" onClick={onCancel}>
            {t.common.cancel}
          </button>
        )
      }
    >
      {(errors) => (
        <>
          <TextAreaField
            label={options ? t.community.question : t.community.body}
            name="body"
            rows={post ? 5 : 3}
            defaultValue={post?.body}
            // The author has just asked to edit the post.
            // eslint-disable-next-line jsx-a11y-x/no-autofocus
            autoFocus={Boolean(post)}
            error={errors.body}
          />

          {options && isFrozen && (
            <div>
              <ul className="poll-frozen" aria-label={t.community.options}>
                {options.map(({ key, text }) => (
                  <li key={key}>{text}</li>
                ))}
              </ul>
              <p className="field-hint">{t.community.optionsFrozen}</p>
            </div>
          )}
          {options && !isFrozen && (
            <fieldset
              className="poll-fields"
              aria-describedby={errors.options ? optionsErrorId : undefined}
            >
              <legend>{t.community.options}</legend>
              {options.map(({ key, text }, i) => (
                <div key={key} className="poll-field">
                  <Field label={t.community.option(i + 1)} name="options" defaultValue={text} />
                  {options.length > minOptions && (
                    <button
                      type="button"
                      className="icon-button"
                      aria-label={t.community.removeOption(i + 1)}
                      onClick={() => {
                        setOptions(options.filter((option) => option.key !== key));
                        focusTools();
                      }}
                    >
                      <Icon name="close" />
                    </button>
                  )}
                </div>
              ))}
              {errors.options && (
                <p id={optionsErrorId} className="field-error">
                  {errors.options(t)}
                </p>
              )}
            </fieldset>
          )}

          {!options && images.length > 0 && (
            <ImageDrafts
              images={images}
              onRemove={(key) => {
                setImageProblem();
                remove(key);
                focusTools();
              }}
            />
          )}
          {!options && video && (
            <div className="post-video">
              <Thumbnail video={video} />
              <span>{video.title}</span>
              <button
                type="button"
                className="icon-button"
                aria-label={t.community.removeVideo}
                onClick={() => {
                  setVideo(null);
                  focusTools();
                }}
              >
                <Icon name="close" />
              </button>
            </div>
          )}

          <div ref={tools} className="post-tools">
            {!options && images.length < maxImages && (
              <>
                <button
                  type="button"
                  className="button button-quiet"
                  onClick={() => fileInput.current?.click()}
                >
                  <Icon name="image" />
                  {t.community.addImages}
                </button>
                <input
                  ref={fileInput}
                  type="file"
                  hidden
                  multiple
                  accept={acceptedImages}
                  aria-label={t.community.addImages}
                  onChange={({ target }) => {
                    setImageProblem(add([...(target.files ?? [])]));
                    // The same file can be chosen again after it was removed.
                    target.value = '';
                  }}
                />
              </>
            )}
            {!options && !video && (
              <DialogButton
                className="button button-quiet"
                label={videoLabel}
                title={t.community.chooseVideo}
              >
                {(close) => (
                  <VideoChoice
                    onChoose={(chosen) => {
                      close();
                      setVideo(chosen);
                      focusTools();
                    }}
                  />
                )}
              </DialogButton>
            )}
            {!isFrozen && !options && images.length === 0 && !video && (
              <button
                type="button"
                className="button button-quiet"
                onClick={() => setOptions([newOption(), newOption()])}
              >
                <Icon name="poll" />
                {t.community.addPoll}
              </button>
            )}
            {!isFrozen && options && (
              <>
                {options.length < maxOptions && (
                  <button
                    type="button"
                    className="button button-quiet"
                    onClick={() => setOptions([...options, newOption()])}
                  >
                    <Icon name="add" />
                    {t.community.addOption}
                  </button>
                )}
                <button
                  type="button"
                  className="button button-quiet"
                  onClick={() => {
                    setOptions(null);
                    focusTools();
                  }}
                >
                  {t.community.removePoll}
                </button>
              </>
            )}
          </div>
          <div role="alert">{imageProblem && <p className="field-error">{imageProblem}</p>}</div>
        </>
      )}
    </Form>
  );
}
