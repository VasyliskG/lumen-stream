import { useQuery } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { rulesQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { DataTable } from '../ui/DataTable.tsx';
import { DialogButton } from '../ui/DialogButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Field, SelectField } from '../ui/Field.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { ModerationNav } from './ModerationNav.tsx';
import { RuleForm } from './RuleForm.tsx';
import { RuleRow } from './RuleRow.tsx';
import { kindOrder, noService, ruleFailure, ruleName, type RuleKind } from './rules.ts';
import { Thresholds } from './Thresholds.tsx';
import { useRules } from './useRules.ts';

const pageSize = 20;

/** What the moderation service does with the texts and findings of the platform. */
export function RulesPage() {
  const t = useMessages();
  return (
    <main className="page page-wide">
      <title>{pageTitle(t.moderation.rulesTitle)}</title>
      <PageHead title={t.moderation.rulesAndThresholds} tabs={<ModerationNav />} />
      <p className="lead">{t.moderation.rulesLead}</p>
      <Rules />
      <Thresholds />
    </main>
  );
}

function Rules() {
  const t = useMessages();
  const { data: rules, error, isPending } = useQuery(rulesQuery);
  const notice = useRef<HTMLParagraphElement>(null);
  const [message, setMessage] = useText();
  const [search, setSearch] = useState('');
  const [kind, setKind] = useState('');
  const [limit, setLimit] = useState(pageSize);

  const wanted = search.trim().toLowerCase();
  const found = kindOrder
    .flatMap((value) => rules?.filter((rule) => rule.kind === value) ?? [])
    .filter((rule) => !kind || rule.kind === kind)
    .filter((rule) => ruleName(t, rule).toLowerCase().includes(wanted));

  return (
    <section className="settings-section" aria-labelledby="rules-title">
      <h2 id="rules-title">{t.moderation.textRules}</h2>
      <p>{t.moderation.textRulesLead}</p>
      {isPending && <p role="status">{t.moderation.loadingRules}</p>}
      <div role="alert">
        {error && <p className="form-error">{errorMessage(error, noService)(t)}</p>}
      </div>
      <p ref={notice} role="status" tabIndex={-1} className="queue-notice">
        {message}
      </p>
      {rules && (
        <>
          <div className="table-tools">
            <Field
              type="search"
              label={t.moderation.findRule}
              name="search"
              autoComplete="off"
              value={search}
              onChange={({ target }) => setSearch(target.value)}
            />
            <SelectField
              label={t.moderation.kind}
              name="kind"
              value={kind}
              onChange={({ target }) => setKind(target.value)}
            >
              <option value="">{t.moderation.allKinds}</option>
              {kindOrder.map((value) => (
                <option key={value} value={value}>
                  {t.moderation.kinds[value].title}
                </option>
              ))}
            </SelectField>
            <DialogButton
              label={t.moderation.addRule}
              title={t.moderation.newRule}
              className="button"
            >
              {(close) => <AddRule ruleCount={rules.length} onClose={close} />}
            </DialogButton>
          </div>
          {found.length === 0 ? (
            <p className="playlist-facts" role="status">
              {rules.length === 0 ? t.moderation.noRules : t.moderation.noRulesFound}
            </p>
          ) : (
            <DataTable
              label={t.moderation.textRules}
              columns={[
                t.moderation.rule,
                t.moderation.kind,
                t.moderation.action,
                t.moderation.state,
                t.common.actions,
              ]}
            >
              {found.slice(0, limit).map((rule) => (
                <RuleRow
                  key={rule.id}
                  rule={rule}
                  ruleCount={rules.length}
                  onDone={(text, isGone) => {
                    setMessage(text);
                    // The row disappears together with the focused button.
                    if (isGone) notice.current?.focus();
                  }}
                />
              ))}
            </DataTable>
          )}
          {found.length > limit && (
            <button
              type="button"
              className="button button-quiet admin-more"
              onClick={() => setLimit(limit + pageSize)}
            >
              {t.common.showMore}
            </button>
          )}
        </>
      )}
    </section>
  );
}

/** Stays open after a rule is added: stop words often come one after another. */
function AddRule({ ruleCount, onClose }: { ruleCount: number; onClose: () => void }) {
  const t = useMessages();
  const [message, setMessage] = useText();
  const [kind, setKind] = useState<RuleKind>('stop_word');
  const [added, setAdded] = useState(0);
  // Not after another kind is chosen: the choice must not lose the focus.
  const [startsFocused, setStartsFocused] = useState(true);
  const { create } = useRules();
  const { recover401 } = useSignInRedirect();

  return (
    <div className="form-group">
      <SelectField
        label={t.moderation.kind}
        name="kind"
        hint={t.moderation.kinds[kind].about}
        value={kind}
        onChange={({ target }) => {
          const chosen = kindOrder.find((value) => value === target.value);
          if (chosen) setKind(chosen);
          setStartsFocused(false);
        }}
      >
        {kindOrder.map((value) => (
          <option key={value} value={value}>
            {t.moderation.kinds[value].title}
          </option>
        ))}
      </SelectField>
      <RuleForm
        // Another kind has another field; after a rule is added, the next one starts.
        key={`${kind}-${added}`}
        kind={kind}
        submitLabel={t.moderation.add}
        startsFocused={startsFocused}
        actions={
          <button type="button" className="link-button" onClick={onClose}>
            {t.common.close}
          </button>
        }
        onSubmit={async (input) => {
          setMessage();
          try {
            await create(input);
          } catch (error) {
            return recover401(error) ? undefined : ruleFailure(error, ruleCount);
          }
          setMessage((t) => t.moderation.ruleAdded(ruleName(t, input)));
          setAdded((n) => n + 1);
          setStartsFocused(true);
          return undefined;
        }}
      />
      <p role="status">{message}</p>
    </div>
  );
}
