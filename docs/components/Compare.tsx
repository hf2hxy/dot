"use client";

import { motion } from "motion/react";
import { Check, Minus } from "lucide-react";
import { APP_SIZES, COMPARE } from "@/lib/data";
import { Reveal } from "./ui";

function Cell({ v }: { v: boolean | string }) {
  if (v === true) return <Check size={17} color="#22c55e" strokeWidth={2.6} />;
  if (v === false) return <Minus size={16} color="#55545f" />;
  return <span style={{ color: "var(--muted)", fontSize: 13 }}>{v}</span>;
}

export default function Compare() {
  const max = Math.max(...APP_SIZES.map((a) => a.mb));
  return (
    <section id="compare" className="section">
      <div className="wrap">
        <Reveal>
          <span className="eyebrow">Compare</span>
          <h2 className="h2">How it stacks up.</h2>
          <p className="lead">The best-known handwriting apps, paid and free. Compiled from the makers&apos; own listings, November 2026. Prices change, so check before you buy.</p>
        </Reveal>

        <Reveal delay={0.1} className="card scroll-x" style={{ marginTop: 40 }}>
          <table className="table">
            <thead>
              <tr><th>App</th><th>Windows</th><th>Mac</th><th>Linux</th><th>Price</th><th>Offline, no account</th><th>PDF notes</th><th>Diagrams</th></tr>
            </thead>
            <tbody>
              {COMPARE.map((r, i) => (
                <motion.tr key={r.app} className={r.me ? "me" : ""} initial={{ opacity: 0 }} whileInView={{ opacity: 1 }} viewport={{ once: true }} transition={{ delay: i * 0.05 }}>
                  <td>{r.app}</td><td><Cell v={r.win} /></td><td><Cell v={r.mac} /></td><td><Cell v={r.linux} /></td>
                  <td style={{ color: r.me ? "var(--green)" : "var(--muted)" }}>{r.price}</td>
                  <td><Cell v={r.offline} /></td><td><Cell v={r.pdf} /></td><td><Cell v={r.diagrams} /></td>
                </motion.tr>
              ))}
            </tbody>
          </table>
        </Reveal>

        <div className="cmp-two" style={{ marginTop: 18 }}>
          <Reveal className="card" style={{ padding: 26 }}>
            <h3 style={{ margin: 0, fontSize: 20 }}>How heavy is each app?</h3>
            <p style={{ color: "var(--muted)", fontSize: 14, margin: "6px 0 20px" }}>Size as listed by each store, against dot! installed.</p>
            <div style={{ display: "grid", gap: 12 }}>
              {APP_SIZES.map((a, i) => (
                <div key={a.app} style={{ display: "grid", gridTemplateColumns: "100px 1fr 76px", alignItems: "center", gap: 12, fontSize: 14 }}>
                  <span style={{ fontWeight: a.app === "dot!" ? 800 : 500 }}>{a.app}</span>
                  <div style={{ height: 12, borderRadius: 6, background: "#202127", overflow: "hidden" }}>
                    <motion.div initial={{ width: 0 }} whileInView={{ width: `${Math.max(2.5, (a.mb / max) * 100)}%` }} viewport={{ once: true }}
                      transition={{ duration: 1.2, delay: i * 0.08, ease: [0.22, 1, 0.36, 1] }}
                      style={{ height: "100%", borderRadius: 6, background: a.app === "dot!" ? "var(--grad)" : "#4b4c56" }} />
                  </div>
                  <span className="mono" style={{ textAlign: "right", color: a.app === "dot!" ? "var(--text)" : "var(--muted)" }}>{a.label}</span>
                </div>
              ))}
            </div>
          </Reveal>
          <Reveal className="card" delay={0.1} style={{ padding: 26 }}>
            <h3 style={{ margin: 0, fontSize: 20 }}>The honest summary</h3>
            <ul style={{ margin: "14px 0 0", paddingLeft: 18, color: "var(--muted)", display: "grid", gap: 10, fontSize: 14.5 }}>
              <li><b style={{ color: "var(--text)" }}>Where dot! leads:</b> the only free app here with pen pressure, PDF annotation and Excalidraw-style diagrams on both Windows and Mac, offline.</li>
              <li>Opens Xournal++ notebooks as they are and saves them back, so switching costs nothing.</li>
              <li>15–30× smaller than the popular paid apps, and 0 % CPU when you aren&apos;t writing.</li>
              <li><b style={{ color: "var(--text)" }}>Not yet:</b> layers, LaTeX, audio recording, handwriting-to-text, and iPad or Android apps.</li>
            </ul>
          </Reveal>
        </div>
      </div>
      <style>{`
        .cmp-two { display: grid; grid-template-columns: minmax(0,1fr) minmax(0,1fr); gap: 18px; }
        @media (max-width: 900px) { .cmp-two { grid-template-columns: minmax(0,1fr); } }
      `}</style>
    </section>
  );
}
