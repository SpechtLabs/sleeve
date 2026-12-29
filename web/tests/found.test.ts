import { expect, test } from "vitest";
import { foundCover, foundName, foundWhere } from "@/lib/found";
import type { Found } from "@/lib/types";

const song = (over: Partial<Found> = {}): Found => ({
  state: "known",
  artist: "Vesper Lanes",
  title: "Brine",
  album: "Salt Year",
  year: "2009",
  files: 1,
  ...over,
});

test("a song says what it is and where it is", () => {
  expect(foundName(song())).toMatchObject({ who: "Vesper Lanes", what: "Brine" });
  expect(foundWhere(song())).toBe("Already on your shelf, on Salt Year (2009)");
  expect(foundWhere(song({ state: "shelved", album: undefined }))).toBe("Shelved as a single");
  expect(foundWhere(song({ state: "attic" }))).toBe(
    "Your shelf has it in the same or better quality, on Salt Year (2009)",
  );
});

test("several songs are named after their album", () => {
  const album = song({ state: "shelved", title: "Salt Year", album: undefined, files: 12 });
  expect(foundName(album)).toMatchObject({ who: "Vesper Lanes", what: "Salt Year (2009)" });
  expect(foundWhere(album)).toBe("Shelved, 12 tracks");
  expect(foundWhere({ ...album, state: "known" })).toBe("Already on your shelf, 12 tracks");
});

test("a question goes by its own name", () => {
  const asked: Found = { state: "asked", title: "Harbour Static - Lanterns", files: 1, question: 4 };
  expect(foundName(asked)).toMatchObject({ who: "Harbour Static", what: "Lanterns" });
  expect(foundName({ ...asked, title: "untitled (3)" })).toMatchObject({ who: "untitled (3)", what: "" });
  expect(foundWhere(asked)).toBe("Waiting for you in the inbox");
});

test("a single shows the picture inside the song", () => {
  expect(foundCover(song({ dir: "Vesper Lanes/Singles", path: "Vesper Lanes/Singles/Brine & Salt.mp3" }))).toBe(
    "/api/cover?dir=Vesper+Lanes%2FSingles&track=Vesper+Lanes%2FSingles%2FBrine+%26+Salt.mp3",
  );
  expect(foundCover(song({ dir: "Vesper Lanes/Salt Year" }))).toBe("/api/cover?dir=Vesper+Lanes%2FSalt+Year");
  expect(foundCover(song())).toBeUndefined();
});
