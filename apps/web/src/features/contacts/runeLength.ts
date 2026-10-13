/** Length in Unicode code points, matching the API's utf8.RuneCountInString limits. */
export function runeLength(text: string): number {
  return Array.from(text).length;
}
