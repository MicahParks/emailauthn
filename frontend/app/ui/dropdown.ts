export function dropdownValue(event: Event): string {
  return (event as CustomEvent<{ item: { value: string } }>).detail.item.value;
}
