import { useMutation } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import type { Rule, RuleInput } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import type { Messages, Text } from '../i18n/messages.ts';
import { useSignInRedirect } from '../social/signIn.ts';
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
  // The rule that the open form started from.
  const [edited, setEdited] = useState<Rule | null>(null);
  const change = useRef<HTMLButtonElement>(null);
  const rules = useRules();
  const { recover401 } = useSignInRedirect();
  const name = ruleName(t, rule);

  function gone() {
    onDone((t) => t.moderation.ruleGone(ruleName(t, rule)), true);
  }

  function close() {
    setEdited(null);
    // The button appears again after the form is closed.
    setTimeout(() => change.current?.focus());
  }

  async function save(seen: Rule, input: RuleInput): Promise<FormFailure<RuleInput> | undefined> {
    try {
      await rules.update(seen, input);
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof RuleChanged) {
        if (!error.current) {
          gone();
          return undefined;
        }
        const { current } = error;
        setEdited(current);
        return {
          message: (t) =>
            t.moderation.ruleChangedWhileEditing(ruleName(t, current), facts(t, current)),
        };
      }
      return ruleFailure(error, ruleCount);
    }
    onDone((t) => t.moderation.ruleSaved(ruleName(t, input)));
    close();
    return undefined;
  }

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
    <li className={`rule${rule.isEnabled ? '' : ' rule-off'}`}>
      <p className="rule-value">{name}</p>
      <p className="playlist-facts">{facts(t, rule)}</p>
      {edited ? (
        <RuleForm
          kind={edited.kind}
          rule={edited}
          submitLabel={t.common.save}
          startsFocused
          onSubmit={(input) => save(edited, input)}
          actions={
            <button type="button" className="link-button" onClick={close}>
              {t.common.cancel}
            </button>
          }
        />
      ) : (
        <>
          <div className="playlist-actions">
            <button
              ref={change}
              type="button"
              className="link-button"
              aria-label={t.moderation.editRule(name)}
              onClick={() => {
                toggle.reset();
                setEdited(rule);
              }}
            >
              {t.common.edit}
            </button>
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
            <DeleteRule
              rule={rule}
              onDeleted={() => onDone((t) => t.moderation.ruleDeleted(ruleName(t, rule)), true)}
            />
          </div>
          <div role="alert">
            {toggle.error && <p className="form-error">{toggleError(toggle.error)(t)}</p>}
          </div>
        </>
      )}
    </li>
  );
}

function toggleError(error: Error): Text {
  if (error instanceof RuleChanged) {
    return (t) => t.moderation.ruleChanged;
  }
  return errorMessage(error, noService);
}

function DeleteRule({ rule, onDeleted }: { rule: Rule; onDeleted: () => void }) {
  const t = useMessages();
  const { recover401 } = useSignInRedirect();
  const rules = useRules();
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const name = ruleName(t, rule);
  const remove = useMutation({
    mutationFn: () => rules.remove(rule.id),
    // Not in the options of mutate: the row is gone by then and would not call them.
    onSuccess: () => {
      // Nothing behind an open dialog can take the focus.
      dialog.current?.close();
      onDeleted();
    },
    onError: (error) => {
      recover401(error);
    },
  });

  return (
    <>
      <button
        type="button"
        className="link-button danger"
        aria-label={t.moderation.deleteRule(name)}
        onClick={() => {
          remove.reset();
          dialog.current?.showModal();
        }}
      >
        {t.common.delete}
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby={titleId}>
        <h2 id={titleId}>{t.moderation.deleteRuleQuestion(name)}</h2>
        <p>{t.moderation.deleteRuleText}</p>
        <div role="alert">
          {remove.error && <p className="form-error">{errorMessage(remove.error, noService)(t)}</p>}
        </div>
        <div className="form-actions">
          <button
            type="button"
            className="button button-danger"
            disabled={remove.isPending}
            onClick={() => remove.mutate()}
          >
            {t.common.delete}
          </button>
          <button type="button" className="link-button" onClick={() => dialog.current?.close()}>
            {t.common.keep}
          </button>
        </div>
      </dialog>
    </>
  );
}
