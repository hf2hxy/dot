"use client";

import { motion } from "motion/react";
import { Apple, Download as DownloadIcon, Monitor, Smartphone, Tablet, Terminal } from "lucide-react";
import { DOWNLOADS, RELEASES, REPO, VERSION, type OS } from "@/lib/data";
import { GithubIcon, Logo, Reveal, useOS } from "./ui";

const OS_ICON: Record<OS, React.ReactNode> = { mac: <Apple size={20} />, windows: <Monitor size={20} />, linux: <Terminal size={20} />, android: <Tablet size={20} />, phone: <Smartphone size={20} /> };

export default function Download() {
  const os = useOS();
  return (
    <section id="download" className="section" style={{ overflow: "hidden" }}>
      <div className="aurora" style={{ top: 0, opacity: 0.9 }} />
      <div className="wrap" style={{ position: "relative", textAlign: "center" }}>
        <Reveal>
          <motion.div initial={{ rotate: -90, scale: 0.6 }} whileInView={{ rotate: 0, scale: 1 }} viewport={{ once: true }} transition={{ type: "spring", stiffness: 120, damping: 14 }}
            style={{ width: 104, height: 104, margin: "0 auto", display: "grid", placeItems: "center", filter: "drop-shadow(0 20px 40px rgba(139,92,246,.45))" }}>
            <Logo size={104} icon />
          </motion.div>
          <h2 className="h2" style={{ marginTop: 26 }}>Get <span>dot</span><span style={{ color: "var(--violet)" }}>!</span> for your computer, tablet or phone.</h2>
          <p className="lead" style={{ margin: "0 auto" }}>Free, no ads, no account needed to write. Version {VERSION}.</p>
        </Reveal>

        <div className="dl-grid" style={{ marginTop: 44, textAlign: "left" }}>
          {DOWNLOADS.map((d, i) => {
            const mine = d.os === os && DOWNLOADS.findIndex((x) => x.os === d.os) === i; // the first of this system's
            const wide = i === DOWNLOADS.length - 1 && DOWNLOADS.length % 2 === 1; // the odd one out spans the row
            return (
              <motion.a key={d.file} href={d.href} initial={{ opacity: 0, y: 24 }} whileInView={{ opacity: 1, y: 0 }} viewport={{ once: true }} transition={{ delay: i * 0.06 }}
                whileHover={{ y: -4 }} className="card"
                style={{ gridColumn: wide ? "1 / -1" : undefined, padding: 20, display: "flex", alignItems: "center", gap: 14, borderColor: mine ? "rgba(139,92,246,.7)" : undefined,
                  background: mine ? "linear-gradient(135deg, rgba(139,92,246,.18), var(--card) 70%)" : undefined }}>
                <span style={{ width: 44, height: 44, borderRadius: 12, background: "#24252b", display: "grid", placeItems: "center", color: mine ? "var(--violet-2)" : "var(--muted)" }}>{OS_ICON[d.os]}</span>
                <span style={{ flex: 1, minWidth: 0 }}>
                  <span style={{ display: "flex", gap: 8, alignItems: "center", fontWeight: 700 }}>{d.label}{mine && <span style={{ fontSize: 11, padding: "2px 8px", borderRadius: 999, background: "var(--violet)", color: "#fff" }}>{d.os === "android" ? "Your tablet" : d.os === "phone" ? "Your phone" : "Your computer"}</span>}</span>
                  <span style={{ display: "block", color: "var(--muted)", fontSize: 13 }}>{d.sub} · {d.size}</span>
                </span>
                <DownloadIcon size={18} color="var(--muted)" />
              </motion.a>
            );
          })}
        </div>

        <Reveal delay={0.1}>
          <p style={{ color: "var(--muted)", fontSize: 13.5, marginTop: 26, maxWidth: 680, marginInline: "auto" }}>
            macOS: the app isn&apos;t notarized yet. If macOS says it can&apos;t be opened, run <code className="mono" style={{ background: "#202127", padding: "2px 6px", borderRadius: 6 }}>xattr -dr com.apple.quarantine /Applications/xynote.app</code> once.
            Windows: if SmartScreen appears, click <i>More info → Run anyway</i>.
            {" "}Linux: unpack the file and run <code className="mono" style={{ background: "#202127", padding: "2px 6px", borderRadius: 6 }}>./install.sh</code>.
            {" "}Android: open the <code className="mono" style={{ background: "#202127", padding: "2px 6px", borderRadius: 6 }}>.apk</code> on the tablet or phone and allow installing from your browser when Android asks.
            {" "}After that, every version updates itself from the app.
          </p>
          <div style={{ display: "flex", justifyContent: "center", gap: 12, marginTop: 20, flexWrap: "wrap" }}>
            <a className="btn btn-ghost" href={RELEASES} target="_blank" rel="noreferrer">All releases</a>
            <a className="btn btn-ghost" href={REPO} target="_blank" rel="noreferrer"><GithubIcon size={17} /> Source on GitHub</a>
          </div>
        </Reveal>
      </div>
      <style>{`
        .dl-grid { display: grid; grid-template-columns: repeat(2, minmax(0,1fr)); gap: 14px; max-width: 880px; margin-inline: auto; }
        @media (max-width: 680px) { .dl-grid { grid-template-columns: minmax(0,1fr); } }
      `}</style>
    </section>
  );
}
