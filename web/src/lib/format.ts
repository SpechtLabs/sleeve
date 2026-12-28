/** 3:58, or 1:02:07 for the rare long one. */
export function clock(seconds: number): string {
  const whole = Math.max(0, Math.round(seconds));
  const hours = Math.floor(whole / 3600);
  const minutes = Math.floor((whole % 3600) / 60);
  const rest = String(whole % 60).padStart(2, "0");
  return hours ? `${hours}:${String(minutes).padStart(2, "0")}:${rest}` : `${minutes}:${rest}`;
}

/** 312 MB, 2.9 GB. Decimal units, as file managers show them. */
export function size(bytes: number): string {
  if (bytes < 1000) return `${bytes} B`;
  const units = ["kB", "MB", "GB", "TB"];
  let value = bytes / 1000;
  let unit = 0;
  while (value >= 1000 && unit < units.length - 1) {
    value /= 1000;
    unit += 1;
  }
  return `${value >= 100 || unit < 2 ? Math.round(value) : value.toFixed(1)} ${units[unit]}`;
}

/** "1 file", "3 files". */
export function plural(count: number, one: string, many = `${one}s`): string {
  return `${count.toLocaleString("en")} ${count === 1 ? one : many}`;
}

const numberWords = ["no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"];

/** "three" up to ten, digits after that. */
export function inWords(count: number): string {
  return numberWords[count] ?? String(count);
}

function sameDay(a: Date, b: Date): boolean {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

/** "Today", "Yesterday" or "12 March 2026". */
export function dayName(unix: number, now = Date.now()): string {
  const date = new Date(unix * 1000);
  const today = new Date(now);
  if (sameDay(date, today)) return "Today";
  if (sameDay(date, new Date(now - 86_400_000))) return "Yesterday";
  return date.toLocaleDateString("en-GB", {
    day: "numeric",
    month: "long",
    year: date.getFullYear() === today.getFullYear() ? undefined : "numeric",
  });
}

/** "14:02". */
export function timeOfDay(unix: number): string {
  return new Date(unix * 1000).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
}

/** "today, 14:02" or "12 March, 14:02". */
export function when(unix: number, now = Date.now()): string {
  const day = dayName(unix, now);
  return `${day === "Today" || day === "Yesterday" ? day.toLowerCase() : day}, ${timeOfDay(unix)}`;
}

/** "40 seconds", "6 minutes", "2 hours". */
export function duration(seconds: number): string {
  if (seconds < 90) return plural(Math.max(1, Math.round(seconds)), "second");
  if (seconds < 5400) return plural(Math.round(seconds / 60), "minute");
  return plural(Math.round(seconds / 3600), "hour");
}

/** "FLAC, 16 bit, 44.1 kHz" or "MP3, 320 kbit/s". */
export function quality(file: { codec: string; bits?: number; rate?: number; bitrate?: number }): string {
  const codec = codecName(file.codec);
  if (file.bits)
    return [codec, `${file.bits} bit`, file.rate ? `${file.rate / 1000} kHz` : ""].filter(Boolean).join(", ");
  return file.bitrate ? `${codec}, ${file.bitrate} kbit/s` : codec;
}

export function codecName(codec: string): string {
  const names: Record<string, string> = {
    flac: "FLAC",
    mp3: "MP3",
    opus: "Opus",
    aac: "AAC",
    alac: "Apple Lossless",
    vorbis: "Vorbis",
    ape: "APE",
    wav: "WAV",
  };
  return names[codec.toLowerCase()] ?? codec.toUpperCase();
}

/** The last part of a path. */
export function baseName(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}
