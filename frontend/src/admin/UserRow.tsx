import { useId, useRef, useState } from 'react';
import type { AdminUser, Role } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import type { Messages, Text } from '../i18n/messages.ts';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { useAccessErrors } from './access.ts';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { Cell } from '../ui/DataTable.tsx';
import { RolesChanged, userError, useUsers } from './useUsers.ts';

/** Every user is a viewer, the other roles can be given and taken away. */
const optionalRoles: Role[] = ['author', 'moderator', 'admin'];

const roleNames = (t: Messages, roles: Role[]) =>
  roles.map((role) => t.admin.roles[role]).join(', ');

type Props = { user: AdminUser; onDone: (message: Text) => void };

export function UserRow({ user, onDone }: Props) {
  const t = useMessages();
  const users = useUsers();
  const recover = useAccessErrors();
  const name = user.displayName;
  const isSelf = user.id === users.me?.id;

  return (
    <tr className={user.isBlocked ? 'row-off' : undefined}>
      <Cell column={t.admin.user} isMain>
        {isSelf ? t.admin.you(name) : name}
        <span className="cell-note">{user.email}</span>
      </Cell>
      <Cell column={t.admin.fields.roles}>{roleNames(t, user.roles)}</Cell>
      <Cell column={t.admin.state}>
        <span className={user.isBlocked ? 'danger' : undefined}>
          {user.isBlocked ? t.admin.blocked : t.admin.active}
        </span>
      </Cell>
      <Cell column={t.admin.registered}>
        <span className="cell-date">{t.format.date(user.createdAt)}</span>
      </Cell>
      <Cell column={t.common.actions}>
        <div className="row-actions">
          <RolesButton user={user} isSelf={isSelf} onDone={onDone} />
          <ConfirmButton
            label={user.isBlocked ? t.admin.unblock : t.admin.block}
            fullLabel={user.isBlocked ? t.admin.unblockUser(name) : t.admin.blockUser(name)}
            question={user.isBlocked ? t.admin.unblockQuestion(name) : t.admin.blockQuestion(name)}
            text={
              user.isBlocked
                ? t.admin.unblockText
                : isSelf
                  ? t.admin.blockSelfText
                  : t.admin.blockText
            }
            isDanger={!user.isBlocked}
            onConfirm={async () => {
              try {
                await users.setBlocked(user, !user.isBlocked);
              } catch (error) {
                return recover(error) ? null : userError(error);
              }
              return undefined;
            }}
            onDone={() =>
              onDone((t) =>
                user.isBlocked ? t.admin.userUnblocked(name) : t.admin.userBlocked(name),
              )
            }
          />
        </div>
      </Cell>
    </tr>
  );
}

type Choice = { roles: Role[] };

function RolesButton({ user, isSelf, onDone }: Props & { isSelf: boolean }) {
  const t = useMessages();
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  // Another number starts the form again with the saved roles.
  const [version, setVersion] = useState(0);
  // The user as the form shows them. The list may load newer roles while the form is
  // open, and they must not pass for the seen ones.
  const [seen, setSeen] = useState(user);
  const users = useUsers();
  const recover = useAccessErrors();

  async function save({ roles }: Choice): Promise<FormFailure<Choice> | undefined> {
    try {
      await users.setRoles(seen, roles);
    } catch (error) {
      if (recover(error)) return undefined;
      if (error instanceof RolesChanged) {
        const { roles: current } = error.current;
        setSeen(error.current);
        return { message: (t) => t.admin.rolesChanged(roleNames(t, current)) };
      }
      return { message: userError(error) };
    }
    dialog.current?.close();
    onDone((t) => t.admin.rolesSaved(user.displayName));
    return undefined;
  }

  return (
    <>
      <button
        type="button"
        className="link-button"
        aria-label={t.admin.changeRolesOf(user.displayName)}
        onClick={() => {
          setSeen(user);
          setVersion((n) => n + 1);
          dialog.current?.showModal();
        }}
      >
        {t.admin.changeRoles}
      </button>
      <dialog ref={dialog} className="dialog" aria-labelledby={titleId}>
        <h2 id={titleId}>{t.admin.rolesTitle(user.displayName)}</h2>
        <RolesForm
          key={version}
          initial={seen.roles}
          isSelf={isSelf}
          onSubmit={save}
          onCancel={() => dialog.current?.close()}
        />
      </dialog>
    </>
  );
}

type RolesFormProps = {
  initial: Role[];
  isSelf: boolean;
  onSubmit: (choice: Choice) => Promise<FormFailure<Choice> | undefined>;
  onCancel: () => void;
};

function RolesForm({ initial, isSelf, onSubmit, onCancel }: RolesFormProps) {
  const t = useMessages();
  const [roles, setRoles] = useState(initial);
  return (
    <Form<Choice>
      submitLabel={t.admin.saveRoles}
      read={() => ({ roles })}
      validate={() => ({})}
      onSubmit={onSubmit}
      actions={
        <button type="button" className="link-button" onClick={onCancel}>
          {t.common.cancel}
        </button>
      }
    >
      {() => (
        <>
          {optionalRoles.map((role) => (
            <label key={role} className="check">
              <input
                type="checkbox"
                checked={roles.includes(role)}
                onChange={({ target }) =>
                  setRoles(
                    target.checked ? [...roles, role] : roles.filter((other) => other !== role),
                  )
                }
              />
              {t.admin.roles[role]}
            </label>
          ))}
          <p className="field-hint">{t.admin.everyoneIsViewer}</p>
          <div role="status">
            {isSelf && !roles.includes('admin') && (
              <p className="notice">{t.admin.ownRoleWarning}</p>
            )}
          </div>
        </>
      )}
    </Form>
  );
}
