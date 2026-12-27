import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { titleId } from './title.ts';

type Props = {
  title: string;
  /** The list that this page belongs to. */
  back?: { to: string; text: string };
  /** Buttons and filters beside the title. */
  actions?: ReactNode;
  /** Links between the pages of the section. */
  tabs?: ReactNode;
};

/** The top of every page: the title, and the tabs of the section under it. */
export function PageHead({ title, back, actions, tabs }: Props) {
  return (
    <>
      {back && (
        <p className="page-back">
          <Link to={back.to}>{back.text}</Link>
        </p>
      )}
      <div className="page-head">
        <h1 id={titleId} tabIndex={-1}>
          {title}
        </h1>
        {actions}
      </div>
      {tabs}
    </>
  );
}
