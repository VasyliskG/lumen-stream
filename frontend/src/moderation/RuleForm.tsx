import { useState, type ReactNode } from 'react';
import type { Rule, RuleInput } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Field, SelectField } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { actions as ruleActions, hasLatin, ranges, validateRule, type RuleKind } from './rules.ts';

type RuleFormProps = {
  kind: RuleKind;
  /** The rule to change; a new one is enabled and has no value yet. */
  rule?: Rule;
  submitLabel: string;
  startsFocused?: boolean;
  onSubmit: (input: RuleInput) => Promise<FormFailure<RuleInput> | undefined>;
  actions?: ReactNode;
};

export function RuleForm({
  kind,
  rule,
  submitLabel,
  startsFocused,
  onSubmit,
  actions,
}: RuleFormProps) {
  const t = useMessages();
  const [value, setValue] = useState(rule?.value ?? '');
  const range = ranges[kind];

  return (
    <Form<RuleInput>
      submitLabel={submitLabel}
      read={(data) => ({
        kind,
        value: String(data.get('value') ?? '').trim(),
        action: data.get('action') === 'reject' ? 'reject' : 'review',
        isEnabled: rule?.isEnabled ?? true,
      })}
      validate={validateRule}
      onSubmit={onSubmit}
      actions={actions}
    >
      {(errors) => (
        <>
          <div>
            <Field
              label={t.moderation.kinds[kind].value}
              name="value"
              autoComplete="off"
              inputMode={range ? 'numeric' : undefined}
              hint={range && t.moderation.rangeHint(range.min, range.max)}
              value={value}
              onChange={({ target }) => setValue(target.value)}
              // The moderator has just asked for this form.
              // eslint-disable-next-line jsx-a11y-x/no-autofocus
              autoFocus={startsFocused}
              error={errors.value}
            />
            <div role="status">
              {!range && hasLatin(value) && (
                <p className="notice latin-warning">
                  {t.moderation.latinWarning(t.moderation.actions.review)}
                </p>
              )}
            </div>
          </div>
          <SelectField
            label={t.moderation.action}
            name="action"
            defaultValue={rule?.action ?? 'review'}
          >
            {ruleActions.map((action) => (
              <option key={action} value={action}>
                {t.moderation.actions[action]}
              </option>
            ))}
          </SelectField>
        </>
      )}
    </Form>
  );
}
