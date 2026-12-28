// A drawn cover for an album without a picture, so that it still has a face.
// The same name always gives the same drawing.

const palettes = [
  ["#1d3b53", "#f2c14e", "#f4f1e8"],
  ["#e8e4d8", "#c8352b", "#1b1b1b"],
  ["#2f4f3a", "#e9b7a0", "#f5f0e1"],
  ["#f0b429", "#1f2a44", "#f7f3e9"],
  ["#5b2a3c", "#e6d3b3", "#d96c4f"],
  ["#c9d6d3", "#274046", "#e05a3a"],
  ["#22252b", "#d7d2c4", "#3f7fbf"],
  ["#e7ded0", "#35524a", "#b8862b"],
  ["#0f5c63", "#f3e9d2", "#f08a4b"],
] as const;

export function hash(text: string): number {
  let value = 7;
  for (const char of text) value = (value * 31 + (char.codePointAt(0) ?? 0)) >>> 0;
  return value;
}

export function palette(seed: string): readonly [string, string, string] {
  return palettes[hash(seed) % palettes.length];
}

export type Shape =
  | { kind: "circle"; cx: number; cy: number; r: number; fill: string }
  | { kind: "rect"; x: number; y: number; width: number; height: number; fill: string; rotate?: number }
  | { kind: "polygon"; points: string; fill: string };

export function drawing(seed: string): { background: string; shapes: Shape[] } {
  const [background, fg, accent] = palette(seed);
  const pattern = hash(`${seed}x`) % 5;
  const a = (hash(`${seed}y`) % 40) + 20;
  const shapes: Shape[] = [];

  if (pattern === 0) {
    [44, 34, 24, 14].forEach((r, index) => {
      shapes.push({ kind: "circle", cx: a + 10, cy: 58, r, fill: index % 2 ? background : fg });
    });
    shapes.push({ kind: "circle", cx: a + 10, cy: 58, r: 5, fill: accent });
  } else if (pattern === 1) {
    for (let index = 0; index < 6; index += 1) {
      shapes.push({
        kind: "rect",
        x: -20 + index * 24,
        y: -20,
        width: 11,
        height: 160,
        fill: index === 3 ? accent : fg,
        rotate: a - 20,
      });
    }
  } else if (pattern === 2) {
    shapes.push({ kind: "circle", cx: 50, cy: 62, r: a / 2 + 14, fill: accent });
    shapes.push({ kind: "rect", x: 0, y: 62, width: 100, height: 38, fill: fg });
    shapes.push({ kind: "rect", x: 0, y: 70, width: 100, height: 3, fill: background });
    shapes.push({ kind: "rect", x: 0, y: 80, width: 100, height: 5, fill: background });
  } else if (pattern === 3) {
    for (let index = 0; index < 25; index += 1) {
      const value = hash(seed + index);
      shapes.push({
        kind: "circle",
        cx: 14 + (index % 5) * 18,
        cy: 14 + Math.floor(index / 5) * 18,
        r: (value % 6) + 2,
        fill: value % 7 === 0 ? accent : fg,
      });
    }
  } else {
    shapes.push({ kind: "polygon", points: `0,100 100,${a} 100,100`, fill: fg });
    shapes.push({ kind: "rect", x: a, y: 12, width: 26, height: 26, fill: accent });
  }
  return { background, shapes };
}
