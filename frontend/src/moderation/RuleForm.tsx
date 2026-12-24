import { useState, type ReactNode } from 'react';
import type { Rule, RuleInput } from '../api/client.ts';
import { Field, SelectField } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { actionLabels, hasLatin, ruleKinds, validateRule, type RuleKind } from './rules.ts';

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
  const [value, setValue] = useState(rule?.value ?? '');
  const { valueLabel, range } = ruleKinds[kind];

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
              label={valueLabel}
              name="value"
              autoComplete="off"
              inputMode={range ? 'numeric' : undefined}
              hint={range && `Ціле число від ${range.min} до ${range.max}`}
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
                  Слово латиницею може збігтися зі схожим українським: «cop» і «сор» для перевірки
                  однакові. Краще оберіть дію «{actionLabels.review}».
                </p>
              )}
            </div>
          </div>
          <SelectField
            label="Що робити з контентом"
            name="action"
            defaultValue={rule?.action ?? 'review'}
          >
            {Object.entries(actionLabels).map(([action, label]) => (
              <option key={action} value={action}>
                {label}
              </option>
            ))}
          </SelectField>
        </>
      )}
    </Form>
  );
}
