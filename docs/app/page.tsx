import Nav from "@/components/Nav";
import Hero from "@/components/Hero";
import Features from "@/components/Features";
import WhatsNew from "@/components/WhatsNew";
import Analytics from "@/components/Analytics";
import Leaderboard from "@/components/Leaderboard";
import Performance from "@/components/Performance";
import Compare from "@/components/Compare";
import Download from "@/components/Download";
import Footer from "@/components/Footer";
import { SmoothScroll } from "@/components/ui";

export default function Page() {
  return (
    <>
      <SmoothScroll />
      <Nav />
      <main>
        <Hero />
        <Features />
        <WhatsNew />
        <Analytics />
        <Leaderboard />
        <Performance />
        <Compare />
        <Download />
      </main>
      <Footer />
    </>
  );
}
