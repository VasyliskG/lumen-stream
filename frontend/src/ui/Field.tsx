import {
  useId,
  useState,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react';
import { useMessages } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';

type Labels = {
  label: string;
  name: string;
  hint?: string;
  error?: Text;
};

type ControlProps = {
  id: string;
  'aria-invalid': true | undefined;
  'aria-describedby': string | undefined;
};

/** Connects a control with its label, hint and error. */
function FieldFrame(
  props: Omit<Labels, 'name'> & { children: (control: ControlProps) => ReactNode },
) {
  const { label, hint, error, children } = props;
  const t = useMessages();
  const id = useId();
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;

  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <div className="field-control">
        {children({
          id,
          'aria-invalid': error ? true : undefined,
          'aria-describedby': describedBy,
        })}
      </div>
      {error && (
        <p id={`${id}-error`} className="field-error">
          {error(t)}
        </p>
      )}
      {hint && !error && (
        <p id={`${id}-hint`} className="field-hint">
          {hint}
        </p>
      )}
    </div>
  );
}

export function Field({
  label,
  hint,
  error,
  type = 'text',
  ...input
}: Labels & InputHTMLAttributes<HTMLInputElement>) {
  const [revealed, setRevealed] = useState(false);
  const t = useMessages();
  const isPassword = type === 'password';

  return (
    <FieldFrame label={label} hint={hint} error={error}>
      {(control) => (
        <>
          <input {...input} {...control} type={isPassword && revealed ? 'text' : type} />
          {isPassword && (
            <button
              type="button"
              className="field-reveal"
              aria-label={revealed ? t.common.hidePassword : t.common.showPassword}
              onClick={() => setRevealed(!revealed)}
            >
              {revealed ? t.common.hide : t.common.show}
            </button>
          )}
        </>
      )}
    </FieldFrame>
  );
}

export function TextAreaField({
  label,
  hint,
  error,
  ...textarea
}: Labels & TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <FieldFrame label={label} hint={hint} error={error}>
      {(control) => <textarea rows={5} {...textarea} {...control} />}
    </FieldFrame>
  );
}

export function SelectField({
  label,
  hint,
  error,
  ...select
}: Labels & SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <FieldFrame label={label} hint={hint} error={error}>
      {(control) => <select {...select} {...control} />}
    </FieldFrame>
  );
}
