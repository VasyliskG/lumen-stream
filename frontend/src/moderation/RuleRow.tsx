import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import type { Rule, RuleInput } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import type { Messages, Text } from '../i18n/messages.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { Cell } from '../ui/DataTable.tsx';
import { DialogButton } from '../ui/DialogButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FormFailure } from '../ui/Form.tsx';
import { RuleForm } from './RuleForm.tsx';
import { noService, ruleFailure, ruleName } from './rules.ts';
import { RuleChanged, useRules } from './useRules.ts';

type Props = {
  rule: Rule;
  ruleCount: number;
  /** Tells the moderator what has happened. `isGone` means that the row disappears. */
  onDone: (message: Text, isGone?: boolean) => void;
};

const facts = (t: Messages, { action, isEnabled }: Rule) =>
  t.moderation.ruleFacts(t.moderation.actions[action], isEnabled);

export function RuleRow({ rule, ruleCount, onDone }: Props) {
  const t = useMessages();
  const rules = useRules();
  const { recover401 } = useSignInRedirect();
  const name = ruleName(t, rule);
  const gone = () => onDone((t) => t.moderation.ruleGone(ruleName(t, rule)), true);

  const toggle = useMutation({
    mutationFn: () => {
      const { kind, value, action, isEnabled } = rule;
      return rules.update(rule, { kind, value, action, isEnabled: !isEnabled });
    },
    onSuccess: () =>
      onDone((t) =>
        rule.isEnabled
          ? t.moderation.ruleDisabled(ruleName(t, rule))
          : t.moderation.ruleEnabled(ruleName(t, rule)),
      ),
    onError: (error) => {
      if (!recover401(error) && error instanceof RuleChanged && !error.current) gone();
    },
  });

  return (
    <tr className={rule.isEnabled ? undefined : 'row-off'}>
      <Cell column={t.moderation.rule} isMain>
        {name}
      </Cell>
      <Cell column={t.moderation.kind}>{t.moderation.kinds[rule.kind].title}</Cell>
      <Cell column={t.moderation.action}>{t.moderation.actions[rule.action]}</Cell>
      <Cell column={t.moderation.state}>
        {rule.isEnabled ? t.moderation.stateOn : t.moderation.stateOff}
      </Cell>
      <Cell column={t.common.actions}>
        <div className="row-actions">
          <DialogButton
            label={t.common.edit}
            fullLabel={t.moderation.editRule(name)}
            title={t.moderation.editRule(name)}
          >
            {(close) => (
              <EditRule
                rule={rule}
                ruleCount={ruleCount}
                onSaved={(text) => {
                  onDone(text);
                  close();
                }}
                onGone={() => {
                  close();
                  gone();
                }}
                onCancel={close}
              />
            )}
          </DialogButton>
          {/* aria-disabled keeps the focus on the button. */}
          <button
            type="button"
            className="link-button"
            aria-label={
              rule.isEnabled ? t.moderation.disableRule(name) : t.moderation.enableRule(name)
            }
            aria-disabled={toggle.isPending}
            onClick={() => {
              if (!toggle.isPending) toggle.mutate();
            }}
          >
            {rule.isEnabled ? t.moderation.disable : t.moderation.enable}
          </button>
          <ConfirmButton
            label={t.common.delete}
            fullLabel={t.moderation.deleteRule(name)}
            question={t.moderation.deleteRuleQuestion(name)}
            text={t.moderation.deleteRuleText}
            isDanger
            onConfirm={async () => {
              try {
                await rules.remove(rule.id);
              } catch (error) {
                return recover401(error) ? null : errorMessage(error, noService);
              }
              return undefined;
            }}
            onDone={() => onDone((t) => t.moderation.ruleDeleted(ruleName(t, rule)), true)}
          />
        </div>
        <div role="alert">
          {toggle.error && <p className="form-error">{toggleError(toggle.error)(t)}</p>}
        </div>
      </Cell>
    </tr>
  );
}

type EditRuleProps = {
  rule: Rule;
  ruleCount: number;
  onSaved: (message: Text) => void;
  onGone: () => void;
  onCancel: () => void;
};

function EditRule({ rule, ruleCount, onSaved, onGone, onCancel }: EditRuleProps) {
  const t = useMessages();
  const { update } = useRules();
  const { recover401 } = useSignInRedirect();
  // The rule that the moderator has seen. The list may load a newer one while the form
  // is open, and it must not pass for the seen one.
  const [seen, setSeen] = useState(rule);

  async function save(input: RuleInput): Promise<FormFailure<RuleInput> | undefined> {
    try {
      await update(seen, input);
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof RuleChanged) {
        if (!error.current) {
          onGone();
          return undefined;
        }
        const { current } = error;
        setSeen(current);
        return {
          message: (t) =>
            t.moderation.ruleChangedWhileEditing(ruleName(t, current), facts(t, current)),
        };
      }
      return ruleFailure(error, ruleCount);
    }
    onSaved((t) => t.moderation.ruleSaved(ruleName(t, input)));
    return undefined;
  }

  return (
    <RuleForm
      kind={seen.kind}
      rule={seen}
      submitLabel={t.common.save}
      startsFocused
      onSubmit={save}
      actions={
        <button type="button" className="link-button" onClick={onCancel}>
          {t.common.cancel}
        </button>
      }
    />
  );
}

function toggleError(error: Error): Text {
  if (error instanceof RuleChanged) {
    return (t) => t.moderation.ruleChanged;
  }
  return errorMessage(error, noService);
}
