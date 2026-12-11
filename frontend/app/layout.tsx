import type { Metadata } from 'next'
import { Public_Sans } from 'next/font/google'
import { Providers } from '@/components/providers'
import { initializeTheme } from '@/lib/theme'
import './globals.css'

const publicSans = Public_Sans({ subsets: ['latin'], variable: '--font-public-sans' })

export const metadata: Metadata = {
  title: { default: 'AI Logistic', template: '%s · AI Logistic' },
  description: 'Operations console',
}

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={publicSans.variable} suppressHydrationWarning>
      <head><script dangerouslySetInnerHTML={{ __html: initializeTheme }} /></head>
      <body className="min-h-dvh font-sans antialiased">
        <Providers>{children}</Providers>
      </body>
    </html>
  )
}
