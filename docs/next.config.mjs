/** @type {import('next').NextConfig} */
const nextConfig = {
  output: "export", // a plain static site: frontend only, no server
  images: { unoptimized: true },
  trailingSlash: true,
};
export default nextConfig;
