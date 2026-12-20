import { DM_Sans, IBM_Plex_Mono, Newsreader } from "next/font/google";

const newsreader = Newsreader({ variable: "--font-newsreader", subsets: ["latin"], axes: ["opsz"] });
const dmSans = DM_Sans({ variable: "--font-dm-sans", subsets: ["latin"] });
const plexMono = IBM_Plex_Mono({ variable: "--font-ibm-plex-mono", subsets: ["latin"], weight: ["400", "500"] });

/** Class names that define the three font CSS variables; put them on <html>. */
export const fontVariables = `${newsreader.variable} ${dmSans.variable} ${plexMono.variable}`;
