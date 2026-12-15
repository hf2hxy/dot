"use client";

import { motion, useScroll, useTransform } from "motion/react";
import { useRef } from "react";
import { ArrowDown, Download } from "lucide-react";
import EditorReplica from "./EditorReplica";
import { DOWNLOADS, PRODUCT_HUNT, REPO, VERSION } from "@/lib/data";
import { GithubIcon, useOS } from "./ui";

const words = ["Notes", "that", "feel", "like"];

export default function Hero() {
  const os = useOS();
  const best = DOWNLOADS.find((d) => d.os === (os ?? "mac")) ?? DOWNLOADS[0];
  const ref = useRef<HTMLDivElement>(null);
  const { scrollYProgress } = useScroll({ target: ref, offset: ["start start", "end start"] });
  const tilt = useTransform(scrollYProgress, [0, 0.5], [14, 0]);
  const lift = useTransform(scrollYProgress, [0, 0.5], [40, 0]);
  const scale = useTransform(scrollYProgress, [0, 0.5], [0.94, 1]);

  return (
    <header ref={ref} style={{ position: "relative", paddingTop: 150, overflow: "hidden" }}>
      <div className="aurora" />
      <div className="grid-bg" />
      <div className="wrap" style={{ position: "relative", textAlign: "center" }}>
        <motion.a
          href="#leaderboard"
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.6 }}
          style={{
            display: "inline-flex", alignItems: "center", gap: 10, padding: "6px 14px 6px 6px", borderRadius: 999,
            background: "rgba(255,255,255,.05)", border: "1px solid var(--line-2)", fontSize: 13.5, color: "var(--muted)",
          }}
        >
          <span style={{ background: "var(--grad)", color: "#fff", fontWeight: 700, fontSize: 12, padding: "3px 10px", borderRadius: 999, whiteSpace: "nowrap" }}>New in {VERSION}</span>
          A new Home, Settings &amp; smoother buttons
          <span aria-hidden>→</span>
        </motion.a>

        <h1 style={{ fontSize: "clamp(46px, 8.4vw, 112px)", lineHeight: 0.95, letterSpacing: "-0.05em", fontWeight: 800, margin: "26px 0 0" }}>
          {words.map((w, i) => (
            <motion.span
              key={w}
              initial={{ opacity: 0, y: 40, filter: "blur(10px)" }}
              animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
              transition={{ duration: 0.9, delay: 0.1 + i * 0.08, ease: [0.22, 1, 0.36, 1] }}
              style={{ display: "inline-block", marginRight: "0.22em" }}
            >
              {w}
            </motion.span>
          ))}
          <br />
          <motion.span
            initial={{ opacity: 0, scale: 0.9, rotate: -4 }}
            animate={{ opacity: 1, scale: 1, rotate: -2 }}
            transition={{ duration: 1, delay: 0.5, type: "spring", stiffness: 120, damping: 12 }}
            className="hand grad-text"
            style={{ display: "inline-block", fontSize: "1.18em", fontWeight: 700, letterSpacing: "-0.01em", padding: "0 .1em" }}
          >
            real ink.
          </motion.span>
        </h1>

        <motion.p
          className="lead"
          initial={{ opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.8, delay: 0.7 }}
          style={{ margin: "26px auto 0" }}
        >
          A fast, free handwriting notebook for Mac, Windows, Linux and Android tablets and phones. Nine pens with real pressure, diagrams that snap,
          graphs and tables, PDFs you can write on, and a Leaderboard for the hours you put in. It opens your Xournal++ notebooks as they are.
        </motion.p>

        <motion.div
          initial={{ opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.8, delay: 0.85 }}
          style={{ display: "flex", gap: 12, justifyContent: "center", flexWrap: "wrap", marginTop: 34 }}
        >
          <a className="btn btn-primary" href={best.href}>
            <Download size={18} /> Download for {os === "windows" ? "Windows" : os === "linux" ? "Linux" : os === "android" || os === "phone" ? "Android" : "Mac"}
          </a>
          <a className="btn btn-ghost" href={REPO} target="_blank" rel="noreferrer">
            <GithubIcon size={18} /> Star on GitHub
          </a>
        </motion.div>
        <motion.p
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          transition={{ delay: 1.1 }}
          style={{ color: "var(--faint)", fontSize: 13, marginTop: 14 }}
        >
          v{VERSION} · {best.size} · free, no ads · <a href="#download" style={{ textDecoration: "underline", textUnderlineOffset: 3 }}>other platforms</a>
        </motion.p>
        <motion.a
          href={PRODUCT_HUNT.badgeHref}
          target="_blank"
          rel="noopener"
          initial={{ opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ delay: 1.2, duration: 0.6 }}
          whileHover={{ y: -2 }}
          style={{ display: "inline-block", marginTop: 22 }}
        >
          <img src={PRODUCT_HUNT.badgeImg} alt="dot! on Product Hunt" width={250} height={54} style={{ width: 250, height: 54 }} />
        </motion.a>
      </div>

      <div className="wrap" style={{ position: "relative", marginTop: 64, perspective: 1600 }}>
        <motion.div
          initial={{ opacity: 0, y: 80 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 1.2, delay: 0.6, ease: [0.22, 1, 0.36, 1] }}
        >
          <motion.div style={{ rotateX: tilt, y: lift, scale, transformOrigin: "50% 0%" }}>
            <EditorReplica />
          </motion.div>
        </motion.div>
        <p style={{ textAlign: "center", color: "var(--muted)", fontSize: 14, marginTop: 22, display: "flex", gap: 8, justifyContent: "center", alignItems: "center", flexWrap: "wrap" }}>
          <ArrowDown size={15} /> This is a live replica. Write on it, press <kbd>F</kbd> for focus mode, <kbd>1</kbd>–<kbd>9</kbd> to switch pens, <kbd>E</kbd> to erase.
        </p>
      </div>
    </header>
  );
}
