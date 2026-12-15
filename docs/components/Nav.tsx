"use client";

import { motion, useMotionValueEvent, useScroll } from "motion/react";
import { useState } from "react";
import { Download } from "lucide-react";
import { DOWNLOADS } from "@/lib/data";
import { Logo, Wordmark, useOS } from "./ui";

export default function Nav() {
  const os = useOS();
  const best = DOWNLOADS.find((d) => d.os === (os ?? "mac")) ?? DOWNLOADS[0];
  const { scrollY } = useScroll();
  const [hidden, setHidden] = useState(false);
  useMotionValueEvent(scrollY, "change", (y) => {
    const prev = scrollY.getPrevious() ?? 0;
    setHidden(y > 400 && y > prev + 4);
    if (y < prev - 4) setHidden(false);
  });

  return (
    <motion.nav
      className="nav"
      initial={{ y: -80, opacity: 0, x: "-50%" }}
      animate={{ y: hidden ? -90 : 0, opacity: 1, x: "-50%" }}
      transition={{ duration: 0.45, ease: [0.22, 1, 0.36, 1] }}
    >
      <a href="#" style={{ display: "flex", alignItems: "center", gap: 10 }} aria-label="dot! home">
        <Logo size={28} />
        <Wordmark size={21} />
      </a>
      <div className="links">
        <a href="#features">Features</a>
        <a href="#analytics">Analytics</a>
        <a href="#leaderboard">Leaderboard</a>
        <a href="#performance">Performance</a>
        <a href="#compare">Compare</a>
      </div>
      <div style={{ flex: 1 }} />
      <a className="btn btn-primary" href={best.href} style={{ height: 40, padding: "0 16px", fontSize: 14, borderRadius: 10 }}>
        <Download size={16} /> Download
      </a>
    </motion.nav>
  );
}
