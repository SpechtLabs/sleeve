/** When G was pressed. The next key names a page then, and means nothing else. */
let pressed = 0;

export const startChord = () => {
  pressed = Date.now();
};
export const endChord = () => {
  pressed = 0;
};
export const inChord = () => Date.now() - pressed < 1500;

/** A person is writing, so letters are letters. */
export function typing(target: EventTarget | null): boolean {
  if (target instanceof HTMLInputElement && target.type === "checkbox") return false;
  return (
    target instanceof HTMLElement && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName))
  );
}
