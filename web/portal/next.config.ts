import type { NextConfig } from 'next';

const nextConfig: NextConfig = {
  output: 'export',
  images: { unoptimized: true },
  transpilePackages: ['@swiftbird/api-sdk', '@swiftbird/shared-types'],
};

export default nextConfig;
