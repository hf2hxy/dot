import type { Metadata, Viewport } from "next";
import { Inter, Caveat, Kalam, Shantell_Sans, Patrick_Hand, JetBrains_Mono } from "next/font/google";
import "./globals.css";

const inter = Inter({ subsets: ["latin"], variable: "--font-inter", display: "swap" });
const caveat = Caveat({ subsets: ["latin"], variable: "--font-caveat", weight: ["500", "600", "700"], display: "swap" });
const kalam = Kalam({ subsets: ["latin"], variable: "--font-kalam", weight: ["400", "700"], display: "swap" });
const shantell = Shantell_Sans({ subsets: ["latin"], variable: "--font-shantell", display: "swap" });
const patrick = Patrick_Hand({ subsets: ["latin"], variable: "--font-patrick", weight: "400", display: "swap" });
const mono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono-face", display: "swap" });

const description =
  "dot! is a fast, offline handwriting notebook for macOS, Windows, Linux, and Android tablets and phones. Pen pressure, nine pens, Excalidraw-style diagrams, PDF annotation, Analytics and a Leaderboard. Opens your Xournal++ notebooks as they are.";

export const metadata: Metadata = {
  metadataBase: new URL("https://dot-docs-brown.vercel.app"),
  title: "dot! · a fast, modern handwriting notebook",
  description,
  icons: { icon: "/images/logo.png", apple: "/images/logo.png" },
  openGraph: {
    title: "dot! · notes that feel like real ink",
    description,
    images: ["/images/editor.png"],
    type: "website",
  },
  twitter: { card: "summary_large_image", title: "dot! · notes that feel like real ink", description, images: ["/images/editor.png"] },
};

export const viewport: Viewport = { themeColor: "#0d0d10", width: "device-width", initialScale: 1 };

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={[inter, caveat, kalam, shantell, patrick, mono].map((f) => f.variable).join(" ")}>
      <body>
        {children}
        <div className="grain" aria-hidden />
      </body>
    </html>
  );
}
