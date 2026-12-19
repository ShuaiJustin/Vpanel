// Keep each value tied to its existing Element Plus column label on small screens.
export function mobileCellStyle({ column }) {
  return { '--mobile-label': JSON.stringify(column.label || '') }
}
