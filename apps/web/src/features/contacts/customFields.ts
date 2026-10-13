import type { CustomFields, JsonValue } from "./api";
import { runeLength } from "./runeLength";

/**
 * Custom fields are edited as name/value rows of text. Values that arrived as
 * other JSON (numbers, lists) keep their original type unless their text is
 * edited, so saving a profile never silently converts data.
 */
export interface FieldRow {
  id: number;
  name: string;
  text: string;
  /** The stored value this row was loaded from, if any. */
  original?: JsonValue;
}

export const MAX_FIELDS = 30;
const MAX_NAME = 64;

let lastRowId = 0;

export function newRow(name = "", original?: JsonValue): FieldRow {
  lastRowId += 1;
  const row: FieldRow = { id: lastRowId, name, text: original === undefined ? "" : displayValue(original) };
  if (original !== undefined) row.original = original;
  return row;
}

export function rowsFromFields(fields: CustomFields): FieldRow[] {
  return Object.entries(fields).map(([name, value]) => newRow(name, value));
}

/** How a stored value reads on screen. */
export function displayValue(value: JsonValue): string {
  return typeof value === "string" ? value : JSON.stringify(value);
}

/** Rows with neither a name nor a value are blank lines and are ignored. */
function filledRows(rows: readonly FieldRow[]): FieldRow[] {
  return rows.filter((row) => row.name.trim() !== "" || row.text.trim() !== "");
}

export function validateRows(rows: readonly FieldRow[]): string | undefined {
  const filled = filledRows(rows);
  if (filled.length > MAX_FIELDS) return `A contact can have at most ${MAX_FIELDS} custom fields.`;
  const names = new Set<string>();
  for (const row of filled) {
    const name = row.name.trim();
    if (!name) return "Give every custom field a name.";
    if (runeLength(name) > MAX_NAME) return `Field names must be ${MAX_NAME} characters or fewer.`;
    if (names.has(name)) return `“${name}” is used for more than one field.`;
    names.add(name);
  }
  return undefined;
}

export function fieldsFromRows(rows: readonly FieldRow[]): CustomFields {
  const fields: CustomFields = {};
  for (const row of filledRows(rows)) {
    const unchanged = row.original !== undefined && row.text === displayValue(row.original);
    fields[row.name.trim()] = unchanged && row.original !== undefined ? row.original : row.text.trim();
  }
  return fields;
}
