export const projectName = (project: string) => `projects/${project}`;

export function lastSegment(name: string): string {
  return name.slice(name.lastIndexOf("/") + 1);
}

export function latestOf<T extends { name: string }>(
  rows: T[] | undefined,
  row: T | null,
): T | null {
  return row && (rows?.find((other) => other.name === row.name) ?? row);
}
