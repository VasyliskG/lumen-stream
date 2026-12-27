import type { ReactNode } from 'react';

type Props = {
  /** The name of the table for screen readers. */
  label: string;
  /** Headings; the same ones go to the cells of the rows. */
  columns: string[];
  isBusy?: boolean;
  /** Rows of `Cell`. */
  children: ReactNode;
};

/** A table over the whole width. On a phone every row turns into a card. */
export function DataTable({ label, columns, isBusy, children }: Props) {
  return (
    <table className="data-table" aria-label={label} aria-busy={isBusy}>
      <thead>
        <tr>
          {columns.map((column) => (
            <th key={column} scope="col">
              {column}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>{children}</tbody>
    </table>
  );
}

type CellProps = {
  /** The heading of the column, a card shows it beside the value. */
  column: string;
  /** The cell that names the row. */
  isMain?: boolean;
  children: ReactNode;
};

export function Cell({ column, isMain, children }: CellProps) {
  return isMain ? (
    <th scope="row">{children}</th>
  ) : (
    <td data-column={column}>
      <div>{children}</div>
    </td>
  );
}
