// Everything the site states, in one place. Performance numbers are the
// ones measured for the README (Apple M1, 8 GB); sample people on the
// Leaderboard and Analytics replicas are made up.

export const VERSION = "0.19.2";
export const REPO = "https://github.com/anikchand461/dot";
export const RELEASES = `${REPO}/releases`;
const PH_POST = "https://www.producthunt.com/posts/dot-22d0e82e-f6ef-4a08-a2f2-3d18724cb9c3";
export const PRODUCT_HUNT = {
  badgeHref: `${PH_POST}?embed=true&utm_source=badge-featured&utm_medium=badge&utm_campaign=badge-dot`,
  badgeImg: "https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=1337431&theme=dark",
  link: `${PH_POST}?utm_source=website&utm_medium=footer`,
};
const latest = (f: string) => `${REPO}/releases/latest/download/${f}`;

export type OS = "mac" | "windows" | "linux" | "android" | "phone";

export const DOWNLOADS: {
  os: OS;
  label: string;
  sub: string;
  file: string;
  size: string;
  href: string;
}[] = [
  { os: "mac", label: "macOS · Apple Silicon", sub: "M1 – M4 Macs", file: "dot-macos-apple-silicon.dmg", size: "15.3 MB", href: latest("dot-macos-apple-silicon.dmg") },
  { os: "mac", label: "macOS · Intel", sub: "Intel Macs, macOS 12+", file: "dot-macos-intel.dmg", size: "16.3 MB", href: latest("dot-macos-intel.dmg") },
  { os: "windows", label: "Windows · x64", sub: "Most PCs, Windows 10+", file: "dot.exe", size: "32.0 MB", href: latest("dot.exe") },
  { os: "windows", label: "Windows · ARM64", sub: "Surface Pro X, Snapdragon", file: "dot-arm64.exe", size: "30.3 MB", href: latest("dot-arm64.exe") },
  { os: "linux", label: "Linux · x86-64", sub: "Ubuntu 22.04, Debian 12+", file: "dot-linux-amd64.tar.gz", size: "13.5 MB", href: latest("dot-linux-amd64.tar.gz") },
  { os: "linux", label: "Linux · ARM64", sub: "ARM PCs and boards", file: "dot-linux-arm64.tar.gz", size: "12.8 MB", href: latest("dot-linux-arm64.tar.gz") },
  { os: "android", label: "Android · tablets", sub: "Android 9+, with a stylus or a finger", file: "dot-android-tab.apk", size: "14.0 MB", href: latest("dot-android-tab.apk") },
  { os: "phone", label: "Android · phones", sub: "Android 9+, laid out for a small screen", file: "dot-android-mobile.apk", size: "14.0 MB", href: latest("dot-android-mobile.apk") },
];

export const PERF_HEADLINES = [
  { value: 3, suffix: "×", label: "faster to open a 17 MB notebook", note: "1.1 s vs 3.5 s in Xournal++" },
  { value: 0, suffix: ".0 %", label: "CPU while idle", note: "Xournal++ keeps using 3.0 %" },
  { value: 73, prefix: "−", suffix: " %", label: "peak memory in a busy split view", note: "4.5 GB → 1.2 GB" },
  { value: 70, prefix: "−", suffix: " %", label: "GPU memory for a page with photos", note: "260 MB → 78 MB" },
];

// Same automated workload on the same Mac; lower is better.
export const VS_XOURNAL = [
  { label: "Open the 17 MB notebook", unit: "s", xopp: 3.5, dot: 1.1, win: "dot" },
  { label: "CPU when idle", unit: "%", xopp: 3.0, dot: 0.0, win: "dot" },
  { label: "Average CPU under load", unit: "%", xopp: 54, dot: 37, win: "dot" },
  { label: "CPU while scrolling", unit: "%", xopp: 75, dot: 40, win: "dot" },
  { label: "CPU while erasing", unit: "%", xopp: 43, dot: 17, win: "dot" },
  { label: "CPU while drawing", unit: "%", xopp: 19, dot: 27, win: "xopp", note: "dot! smooths every stroke into curves while you write." },
] as const;

export const MEMORY_WINS = [
  { label: "Scrolling a 65-page PDF", before: "1.2 GB+", after: "490 MB", pct: 59 },
  { label: "Busy split view, 4 minutes", before: "4.5 GB", after: "1.2 GB", pct: 73 },
  { label: "Home with 14 notebooks", before: "440 MB", after: "233 MB", pct: 47 },
  { label: "PDF engine after closing a 129-page PDF (0.9.1)", before: "98 MB", after: "18 MB", pct: 82 },
];

export const APP_SIZES = [
  { app: "dot!", mb: 30, label: "28–30 MB" },
  { app: "Xournal++", mb: 243, label: "~243 MB" },
  { app: "Noteshelf 3", mb: 416, label: "~416 MB" },
  { app: "Notability", mb: 417, label: "~417 MB" },
  { app: "Goodnotes", mb: 759, label: "~759 MB" },
];

type Yes = true | false | string;
export const COMPARE: { app: string; win: Yes; mac: Yes; linux: Yes; price: string; offline: Yes; pdf: Yes; diagrams: Yes; me?: boolean }[] = [
  { app: "dot!", win: true, mac: true, linux: true, price: "Free, no ads", offline: true, pdf: true, diagrams: "Excalidraw-style", me: true },
  { app: "Goodnotes", win: true, mac: true, linux: false, price: "$11.99 / yr +", offline: "partly", pdf: true, diagrams: "basic" },
  { app: "Notability", win: false, mac: true, linux: false, price: "Free tier · paid", offline: "partly", pdf: true, diagrams: "basic" },
  { app: "OneNote", win: true, mac: true, linux: "web", price: "Free", offline: "account", pdf: "printouts", diagrams: "basic" },
  { app: "Xournal++", win: true, mac: true, linux: true, price: "Free", offline: true, pdf: true, diagrams: "basic" },
  { app: "Rnote", win: true, mac: "unofficial", linux: true, price: "Free", offline: true, pdf: "import", diagrams: true },
  { app: "Excalidraw", win: "web", mac: "web", linux: "web", price: "Free · Plus $6/mo", offline: "mostly", pdf: false, diagrams: true },
];

// ---- the replicas' sample data (made up) ----

export const PLAYERS_ALL = [
  { name: "Maya R.", xp: 4820, level: 9, title: "Sage", hue: "#f59e0b", initials: "MR" },
  { name: "You", xp: 3079, level: 8, title: "Scholar", hue: "#8b5cf6", initials: "YOU", me: true },
  { name: "Leo K.", xp: 2604, level: 7, title: "Scribe", hue: "#3b82f6", initials: "LK" },
  { name: "Aarav S.", xp: 1980, level: 6, title: "Scribe", hue: "#22c55e", initials: "AS" },
  { name: "Noor F.", xp: 1412, level: 5, title: "Note-taker", hue: "#ec4899", initials: "NF" },
  { name: "Tomás P.", xp: 860, level: 4, title: "Note-taker", hue: "#14b8a6", initials: "TP" },
  { name: "Ivy C.", xp: 420, level: 3, title: "Sketcher", hue: "#f97316", initials: "IC" },
];

export const PLAYERS_WEEK = [
  { name: "You", xp: 518, level: 8, title: "Scholar", hue: "#8b5cf6", initials: "YOU", me: true },
  { name: "Leo K.", xp: 402, level: 7, title: "Scribe", hue: "#3b82f6", initials: "LK" },
  { name: "Maya R.", xp: 377, level: 9, title: "Sage", hue: "#f59e0b", initials: "MR" },
  { name: "Noor F.", xp: 260, level: 5, title: "Note-taker", hue: "#ec4899", initials: "NF" },
  { name: "Aarav S.", xp: 214, level: 6, title: "Scribe", hue: "#22c55e", initials: "AS" },
  { name: "Ivy C.", xp: 96, level: 3, title: "Sketcher", hue: "#f97316", initials: "IC" },
  { name: "Tomás P.", xp: 41, level: 4, title: "Note-taker", hue: "#14b8a6", initials: "TP" },
];

export const TOOLS_USED = [
  { name: "Ballpoint pen", n: 7972 },
  { name: "Fountain pen", n: 987 },
  { name: "Calligraphy pen", n: 573 },
  { name: "Rainbow pen", n: 448 },
  { name: "Glitter pen", n: 251 },
  { name: "Lasso", n: 87 },
  { name: "Eraser", n: 72 },
];

export const BADGES = [
  { name: "First hour", desc: "Write for an hour in total", kind: "time", earned: true },
  { name: "On a roll", desc: "Write 3 days in a row", kind: "streak", earned: true },
  { name: "Ink flows", desc: "Draw 1,000 strokes", kind: "ink", earned: true },
  { name: "Rainbow", desc: "Write with the rainbow pen", kind: "pen", earned: true },
  { name: "Night owl", desc: "Half an hour after midnight", kind: "night", earned: false, progress: 0.6 },
  { name: "Ten hours", desc: "Ten hours of writing", kind: "time", earned: false, progress: 0.86 },
  { name: "Week streak", desc: "Write 7 days in a row", kind: "streak", earned: false, progress: 0.43 },
  { name: "Ink master", desc: "Draw 10,000 strokes", kind: "ink", earned: false, progress: 0.31 },
];
