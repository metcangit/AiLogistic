import type { NextConfig } from 'next'

// The Go API runs separately. Requests to /api/v1/* are forwarded to it, so the browser
// sees one site: no CORS setup is needed and the refresh-token cookie (path /api/v1/auth) just works.
const apiUrl = (process.env.API_URL || 'http://localhost:8081').replace(/\/+$/, '')

const nextConfig: NextConfig = {
  // The dev-mode "N" badge sits over Sign out at the bottom of the sidebar.
  devIndicators: false,
  async rewrites() {
    return [{ source: '/api/v1/:path*', destination: `${apiUrl}/api/v1/:path*` }]
  },
}

export default nextConfig
