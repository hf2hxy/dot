import { PRODUCT_HUNT, REPO, VERSION } from "@/lib/data";
import { GithubIcon, Logo, Wordmark } from "./ui";

export default function Footer() {
  const col = (title: string, links: [string, string][]) => (
    <div>
      <div style={{ color: "var(--text)", fontWeight: 700, marginBottom: 12 }}>{title}</div>
      <div style={{ display: "grid", gap: 8 }}>
        {links.map(([l, h]) => <a key={l} href={h} style={{ color: "var(--muted)" }}>{l}</a>)}
      </div>
    </div>
  );
  return (
    <footer className="footer">
      <div className="wrap" style={{ display: "grid", gridTemplateColumns: "minmax(0,1.4fr) repeat(3, minmax(0,1fr))", gap: 30 }} >
        <div>
          <div style={{ display: "flex", alignItems: "center", gap: 10 }}><Logo size={28} /><Wordmark size={20} /></div>
          <p style={{ marginTop: 12, maxWidth: 320 }}>A fast, modern handwriting notebook. Free and open source, made by one developer who loves Xournal++.</p>
          <div style={{ display: "flex", gap: 18, flexWrap: "wrap", marginTop: 6 }}>
            <a href={REPO} target="_blank" rel="noopener" style={{ display: "inline-flex", alignItems: "center", gap: 8 }}><GithubIcon size={16} /> GitHub</a>
            <a href={PRODUCT_HUNT.link} target="_blank" rel="noopener" style={{ display: "inline-flex", alignItems: "center", gap: 8 }}>
              <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden><circle cx="8" cy="8" r="8" fill="#ff6154" /><path d="M6.4 4.4h2.3a2 2 0 0 1 0 4H6.4v3.2H5V4.4h1.4Zm0 1.3v1.4h2.3a.7.7 0 0 0 0-1.4H6.4Z" fill="#fff" /></svg>
              Product Hunt
            </a>
          </div>
        </div>
        {col("Product", [["Features", "#features"], ["What's new", "#new"], ["Analytics", "#analytics"], ["Leaderboard", "#leaderboard"]])}
        {col("Compare", [["Performance", "#performance"], ["vs other apps", "#compare"], ["Download", "#download"]])}
        {col("Project", [["Releases", `${REPO}/releases`], ["Report an issue", `${REPO}/issues`], ["Product Hunt", PRODUCT_HUNT.link], ["Apache 2.0 license", `${REPO}/blob/main/LICENSE`]])}
      </div>
      <div className="wrap" style={{ marginTop: 40, display: "flex", justifyContent: "space-between", flexWrap: "wrap", gap: 10, fontSize: 13, color: "var(--faint)" }}>
        <span>dot! v{VERSION}</span>
        <span>Leaderboard and Analytics on this page show sample data.</span>
      </div>
      <style>{`@media (max-width: 760px) { .footer .wrap:first-child { grid-template-columns: minmax(0,1fr) minmax(0,1fr) !important; } }`}</style>
    </footer>
  );
}
