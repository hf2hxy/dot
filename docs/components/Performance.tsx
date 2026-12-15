"use client";

import { motion } from "motion/react";
import { MEMORY_WINS, PERF_HEADLINES, VS_XOURNAL } from "@/lib/data";
import { CountUp, Reveal } from "./ui";

export default function Performance() {
  return (
    <section id="performance" className="section">
      <div className="wrap">
        <Reveal>
          <span className="eyebrow">Performance</span>
          <h2 className="h2">Fast, light,<br /><span style={{ color: "var(--muted)" }}>and measured.</span></h2>
          <p className="lead">Every number here was measured on a real Mac, an Apple M1 with 8 GB of memory, with real notebooks. Where Xournal++ does better, we say so.</p>
        </Reveal>

        <div className="perf-heads" style={{ marginTop: 48 }}>
          {PERF_HEADLINES.map((h, i) => (
            <Reveal key={h.label} delay={i * 0.07}>
              <div className="card" style={{ padding: 24, height: "100%" }}>
                <div className="mono grad-text" style={{ fontSize: "clamp(40px, 5vw, 58px)", fontWeight: 800, letterSpacing: "-0.04em", lineHeight: 1 }}>
                  {h.prefix}<CountUp to={h.value} duration={1.8} />{h.suffix}
                </div>
                <div style={{ fontWeight: 600, marginTop: 12 }}>{h.label}</div>
                <div style={{ color: "var(--muted)", fontSize: 13.5, marginTop: 4 }}>{h.note}</div>
              </div>
            </Reveal>
          ))}
        </div>

        <div className="perf-two" style={{ marginTop: 18 }}>
          <Reveal className="card" style={{ padding: 26 }}>
            <h3 style={{ margin: 0, fontSize: 20 }}>Same workload, same Mac</h3>
            <p style={{ color: "var(--muted)", fontSize: 14, margin: "6px 0 20px" }}>58 pages, 17,464 handwritten strokes: drawing, scrolling, zooming, erasing, idle. Lower is better.</p>
            <div style={{ display: "grid", gap: 18 }}>
              {VS_XOURNAL.map((r, i) => {
                const m = Math.max(r.xopp, r.dot) || 1;
                return (
                  <div key={r.label}>
                    <div style={{ display: "flex", justifyContent: "space-between", fontSize: 14, marginBottom: 7 }}>
                      <span>{r.label}</span>
                      <span style={{ fontSize: 12, fontWeight: 700, color: r.win === "dot" ? "var(--green)" : "var(--orange)" }}>{r.win === "dot" ? "dot! wins" : "Xournal++ wins"}</span>
                    </div>
                    {[{ n: "Xournal++", v: r.xopp, c: "#4b4c56" }, { n: "dot!", v: r.dot, c: "var(--violet)" }].map((b) => (
                      <div key={b.n} style={{ display: "grid", gridTemplateColumns: "74px 1fr 52px", alignItems: "center", gap: 10, fontSize: 12.5, marginTop: 4 }}>
                        <span style={{ color: "var(--muted)" }}>{b.n}</span>
                        <div style={{ height: 10, borderRadius: 5, background: "#202127", overflow: "hidden" }}>
                          <motion.div initial={{ width: 0 }} whileInView={{ width: `${Math.max(1, (b.v / m) * 100)}%` }} viewport={{ once: true }}
                            transition={{ duration: 1.1, delay: i * 0.06, ease: [0.22, 1, 0.36, 1] }} style={{ height: "100%", borderRadius: 5, background: b.c }} />
                        </div>
                        <span className="mono" style={{ textAlign: "right" }}>{b.v.toFixed(r.unit === "s" || r.label.includes("idle") ? 1 : 0)}{r.unit === "s" ? " s" : " %"}</span>
                      </div>
                    ))}
                    {"note" in r && r.note && <div style={{ color: "var(--faint)", fontSize: 12, marginTop: 5 }}>{r.note}</div>}
                  </div>
                );
              })}
            </div>
          </Reveal>

          <Reveal className="card" delay={0.1} style={{ padding: 26 }}>
            <h3 style={{ margin: 0, fontSize: 20 }}>Memory, before and after</h3>
            <p style={{ color: "var(--muted)", fontSize: 14, margin: "6px 0 20px" }}>App memory as Activity Monitor shows it, including the GPU.</p>
            <div style={{ display: "grid", gap: 14 }}>
              {MEMORY_WINS.map((m, i) => (
                <motion.div key={m.label} initial={{ opacity: 0, y: 14 }} whileInView={{ opacity: 1, y: 0 }} viewport={{ once: true }} transition={{ delay: i * 0.08 }}
                  style={{ padding: 16, borderRadius: 12, background: "#202127", display: "grid", gridTemplateColumns: "1fr auto", gap: 6, alignItems: "center" }}>
                  <span style={{ fontWeight: 600, fontSize: 14.5 }}>{m.label}</span>
                  <span className="mono" style={{ color: "var(--green)", fontWeight: 800, fontSize: 18 }}>−<CountUp to={m.pct} /> %</span>
                  <span style={{ color: "var(--muted)", fontSize: 13 }}>
                    <s style={{ color: "var(--faint)" }}>{m.before}</s> → <b style={{ color: "var(--text)" }}>{m.after}</b>
                  </span>
                </motion.div>
              ))}
            </div>
            <p style={{ color: "var(--faint)", fontSize: 12.5, marginTop: 18 }}>Xournal++ still uses less memory at idle (147 vs 202 MB) and at peak; dot! keeps visible pages ready on the GPU so scrolling stays cheap.</p>
          </Reveal>
        </div>
      </div>
      <style>{`
        .perf-heads { display: grid; grid-template-columns: repeat(4, minmax(0,1fr)); gap: 18px; }
        .perf-two { display: grid; grid-template-columns: minmax(0,1.1fr) minmax(0,1fr); gap: 18px; }
        @media (max-width: 1000px) { .perf-heads { grid-template-columns: repeat(2, minmax(0,1fr)); } .perf-two { grid-template-columns: minmax(0,1fr); } }
        @media (max-width: 520px) { .perf-heads { grid-template-columns: minmax(0,1fr); } }
      `}</style>
    </section>
  );
}
