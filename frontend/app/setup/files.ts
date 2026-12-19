export type FileGroup<T> = { path: string; description: string; files: T[] };

function directoryOf(paths: string[]): string {
  const parts = paths[0].split("/").slice(0, -1);
  let depth = parts.length;
  for (const path of paths) {
    const other = path.split("/");
    let same = 0;
    while (same < depth && other[same] === parts[same]) same++;
    depth = same;
  }
  return parts.slice(0, depth).join("/");
}

export function groupFiles<T extends { path: string; description: string }>(
  files: T[],
): FileGroup<T>[] {
  const groups: FileGroup<T>[] = [];
  for (const file of files) {
    const last = groups[groups.length - 1];
    if (last && last.description === file.description) last.files.push(file);
    else groups.push({ path: file.path, description: file.description, files: [file] });
  }
  return groups.map((group) => {
    if (group.files.length === 1) return group;
    const directory = directoryOf(group.files.map((file) => file.path));
    return { ...group, path: directory === "" ? group.path : `${directory}/` };
  });
}
