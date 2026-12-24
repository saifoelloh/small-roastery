import { describe, expect, it } from "vitest";
import { announcementFor, announcementLang } from "./announcement";

const store = (announcement: string, announcement_en: string) => ({ announcement, announcement_en });

describe("announcementFor", () => {
  it("[ADM-05] /en shows the English text when it is set", () => {
    expect(announcementFor(store("Libur tanggal 25", "Closed on the 25th"), "en")).toBe("Closed on the 25th");
  });

  it("[ADM-05] /en falls back to the Indonesian text when the English one is empty", () => {
    expect(announcementFor(store("Libur tanggal 25", ""), "en")).toBe("Libur tanggal 25");
  });

  it("[ADM-05] whitespace-only English text counts as empty", () => {
    expect(announcementFor(store("Libur tanggal 25", "  \n "), "en")).toBe("Libur tanggal 25");
  });

  it("[ADM-05] /id always shows the Indonesian text, even when the English one is set", () => {
    expect(announcementFor(store("Libur tanggal 25", "Closed on the 25th"), "id")).toBe("Libur tanggal 25");
  });

  it("[ADM-05] /id shows nothing when only the English text is set", () => {
    expect(announcementFor(store("", "Closed on the 25th"), "id")).toBe("");
  });

  it("[ADM-05] /en shows the English text even when the Indonesian one is empty", () => {
    expect(announcementFor(store("", "Closed on the 25th"), "en")).toBe("Closed on the 25th");
  });

  it("[ADM-05] both empty is empty in both languages", () => {
    expect(announcementFor(store("", ""), "en")).toBe("");
    expect(announcementFor(store("", ""), "id")).toBe("");
  });

  it("[ADM-05] no store answer (API down) is empty, never a crash", () => {
    expect(announcementFor(null, "en")).toBe("");
    expect(announcementFor(null, "id")).toBe("");
  });

  it("[ADM-05] an API answer without announcement_en still shows the Indonesian text on /en", () => {
    const old = { announcement: "Libur tanggal 25" } as Parameters<typeof announcementFor>[0];
    expect(announcementFor(old, "en")).toBe("Libur tanggal 25");
  });
});

describe("announcementLang", () => {
  it("[ADM-05] marks the text as Indonesian only when an English page falls back to it", () => {
    expect(announcementLang(store("Libur tanggal 25", "  "), "en")).toBe("id");
    expect(announcementLang(store("Libur tanggal 25", "Closed on the 25th"), "en")).toBeUndefined();
    expect(announcementLang(store("Libur tanggal 25", ""), "id")).toBeUndefined();
  });
});
